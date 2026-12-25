package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// CommissionStatus 是订单佣金的状态，没有佣金的订单为空。
type CommissionStatus string

const (
	CommissionPending CommissionStatus = "pending"
	CommissionPaid    CommissionStatus = "paid"
	// CommissionInvalid 表示不发放：订单取消、管理员作废，或没有可以收取佣金的上级
	CommissionInvalid CommissionStatus = "invalid"
)

func (s CommissionStatus) valid() bool {
	switch s {
	case CommissionPending, CommissionPaid, CommissionInvalid:
		return true
	default:
		return false
	}
}

func (s CommissionStatus) column() sql.NullString {
	return sql.NullString{String: string(s), Valid: true}
}

// commissionHoldDays 是订单完成后等待确认的天数，期间管理员可以作废佣金。
const (
	commissionHoldDays = 3
	commissionHold     = commissionHoldDays * 24 * time.Hour
)

// commissionRule 返回 inviter 直接邀请的用户下单时的佣金比例，以及是否只计首单。
func (s *InviteSettings) commissionRule(inviter *db.User) (percent int32, firstOnly bool) {
	percent = s.CommissionRate
	if inviter.CommissionRate != nil {
		percent = *inviter.CommissionRate
	}
	switch mode := CommissionMode(inviter.CommissionMode); mode {
	case CommissionSystem:
		return percent, s.CommissionFirstOrderOnly
	case CommissionEvery:
		return percent, false
	case CommissionFirst:
		return percent, true
	default:
		panic("未知返佣方式：" + string(mode))
	}
}

// shares 返回各级上级在一笔佣金中分得的百分比，合计不超过 100。
func (s *InviteSettings) shares() []int32 {
	if !s.DistributionEnabled {
		return []int32{100}
	}
	return []int32{s.DistributionRateL1, s.DistributionRateL2, s.DistributionRateL3}
}

// hasShares 判断是否有任何一级能分得佣金。
func (s *InviteSettings) hasShares() bool {
	return slices.ContainsFunc(s.shares(), func(percent int32) bool { return percent > 0 })
}

// addCommission 填写新订单的邀请人和佣金，在发放前不会再变。只有仍需在线支付的金额计佣，
// 余额抵扣和旧套餐折抵的钱在首次付款时已经计过。buyer 必须已锁定。
func (o *Orders) addCommission(ctx context.Context, q *db.Queries, buyer *db.User, order *db.CreateOrderParams) error {
	if buyer.InviterID == nil || order.TotalAmount == 0 {
		return nil
	}
	inviter, err := q.UserByID(ctx, *buyer.InviterID)
	if err != nil {
		return err
	}
	order.InviterID = &inviter.ID
	percent, firstOnly := o.settings.Get().Invite.commissionRule(&inviter)
	amount := order.TotalAmount * int64(percent) / 100
	if amount == 0 {
		return nil
	}
	if firstOnly {
		paid, err := q.HasPaidOrder(ctx, &buyer.ID)
		if err != nil || paid {
			return err
		}
	}
	order.CommissionAmount, order.CommissionStatus = amount, CommissionPending.column()
	return nil
}

// Commissions 负责发放佣金，以及把佣金转入余额。
type Commissions struct {
	store    *store.Store
	settings *SettingsStore
}

func NewCommissions(s *store.Store, settings *SettingsStore) *Commissions {
	return &Commissions{store: s, settings: settings}
}

var (
	errCommissionSettled  = httpx.Conflict("佣金状态已变化，请刷新后重试")
	errNoReceiver         = httpx.Conflict("没有可以领取佣金的邀请人：已删除或已封禁")
	errCommissionTooSmall = httpx.Conflict("按当前分销比例计算，各级佣金都为 0")
)

// PayDue 发放确认期已满的佣金，可以重复或同时执行。
func (c *Commissions) PayDue(ctx context.Context, now time.Time) error {
	settings := c.settings.Get().Invite
	if !settings.CommissionAutoConfirm {
		return nil
	}
	// 此时发放会把佣金全部作废，保留到设置修正后再发放
	if !settings.hasShares() {
		return errors.New("已开启三级分销，但三级比例均为 0，佣金没有发放，请修改邀请佣金设置")
	}
	before := now.UTC().Add(-commissionHold)
	return eachOrder(func(after int64) ([]int64, error) {
		return c.store.DueCommissions(ctx, db.DueCommissionsParams{CompletedAt: &before, AfterID: after, Limit: orderBatch})
	}, func(id int64) error {
		// 期间已由其他实例发放或由管理员作废的不需要处理
		if err := c.pay(ctx, id, false); !errors.Is(err, errCommissionSettled) {
			return err
		}
		return nil
	})
}

// pay 把待确认的佣金发放给各级上级。被封禁的上级不发放，其份额也不转给其他人。
// 没有发放任何金额时，manual 为真则返回原因并保持待确认，否则改为无效。
func (c *Commissions) pay(ctx context.Context, id int64, manual bool) error {
	return c.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		settings := c.settings.Get().Invite
		shares := settings.shares()
		order, err := q.OrderByID(ctx, id)
		if err != nil {
			return notFound(err)
		}
		found, err := uplines(ctx, q, &order, len(shares))
		if err != nil {
			return err
		}
		ids := make([]int64, len(found))
		for i := range found {
			ids[i] = found[i].ID
		}
		if _, err := q.LockUsers(ctx, ids); err != nil {
			return err
		}
		if order, err = q.LockOrder(ctx, id); err != nil {
			return err
		}
		if CommissionStatus(order.CommissionStatus.String) != CommissionPending {
			return errCommissionSettled
		}
		if order.Status != billing.OrderCompleted && order.Status != billing.OrderSurplused {
			return httpx.Conflict("订单完成后才能发放佣金")
		}
		users, err := uplines(ctx, q, &order, len(shares))
		if err != nil {
			return err
		}
		// 等待锁期间邀请关系有变化
		if !slices.EqualFunc(users, ids, func(u db.User, id int64) bool { return u.ID == id }) {
			return store.ErrRetry
		}
		account := AccountBalance
		if settings.WithdrawEnabled {
			account = AccountCommission
		}
		var paid int64
		reason := errNoReceiver
		for i := range users {
			amount := order.CommissionAmount * int64(shares[i]) / 100
			if users[i].Banned {
				continue
			}
			if amount == 0 {
				reason = errCommissionTooSmall
				continue
			}
			err := q.CreateCommissionLog(ctx, db.CreateCommissionLogParams{OrderID: id, Level: int8(i + 1), UserID: &users[i].ID, Amount: amount})
			if err != nil {
				return err
			}
			err = BalanceChange{UserID: users[i].ID, Account: account, Kind: BalanceCommission, Amount: amount, Ref: order.OrderNo}.Apply(ctx, q)
			if err != nil {
				return err
			}
			paid += amount
		}
		status := CommissionPaid
		if paid == 0 {
			if manual {
				return reason
			}
			status = CommissionInvalid
		}
		return q.SetOrderCommission(ctx, db.SetOrderCommissionParams{CommissionStatus: status.column(), CommissionPaid: paid, ID: id})
	})
}

// uplines 从订单的邀请人开始向上返回最多 limit 级上级，遇到已删除的用户、下单人自己或重复的用户时停止。
func uplines(ctx context.Context, q *db.Queries, order *db.Order, limit int) ([]db.User, error) {
	var out []db.User
	for next := order.InviterID; next != nil && len(out) < limit; {
		if order.UserID != nil && *order.UserID == *next || slices.ContainsFunc(out, func(u db.User) bool { return u.ID == *next }) {
			break
		}
		user, err := q.UserByID(ctx, *next)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, err
		}
		out = append(out, user)
		next = user.InviterID
	}
	return out, nil
}

// SetStatus 由管理员发放、作废或恢复一笔订单的佣金。已发放的不能再改，否则会重复发放。
func (c *Commissions) SetStatus(ctx context.Context, id int64, status CommissionStatus) error {
	from := CommissionPending
	switch status {
	case CommissionPaid:
		return c.pay(ctx, id, true)
	case CommissionInvalid:
	case CommissionPending:
		from = CommissionInvalid
	default:
		return httpx.Invalid("佣金状态不正确")
	}
	return c.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		order, err := q.LockOrder(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if CommissionStatus(order.CommissionStatus.String) != from {
			return errCommissionSettled
		}
		if order.Status == billing.OrderCancelled {
			return httpx.Conflict("订单已取消，不能恢复佣金")
		}
		return q.SetOrderCommission(ctx, db.SetOrderCommissionParams{CommissionStatus: status.column(), ID: id})
	})
}

// Logs 返回用户得到的佣金，新的在前。
func (c *Commissions) Logs(ctx context.Context, userID int64, page httpx.Page) ([]db.ListCommissionsRow, int64, error) {
	total, err := c.store.CountCommissions(ctx, &userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := c.store.ListCommissions(ctx, db.ListCommissionsParams{UserID: &userID, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// Transfer 把佣金余额转入余额，不能反向转回。
func (c *Commissions) Transfer(ctx context.Context, userID, amount int64) error {
	if amount <= 0 {
		return httpx.Invalid("请填写划转金额")
	}
	return c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return notFound(err)
		}
		err := BalanceChange{UserID: userID, Account: AccountCommission, Kind: BalanceTransfer, Amount: -amount}.Apply(ctx, q)
		if err != nil {
			return err
		}
		return BalanceChange{UserID: userID, Account: AccountBalance, Kind: BalanceTransfer, Amount: amount}.Apply(ctx, q)
	})
}
