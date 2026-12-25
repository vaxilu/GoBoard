package service

import (
	"context"
	"database/sql"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// Account 是用户的两个余额账户。
type Account string

const (
	AccountBalance    Account = "balance"
	AccountCommission Account = "commission"
)

// BalanceKind 是余额变动的类型。
type BalanceKind string

const (
	BalanceByAdmin BalanceKind = "admin"
	// BalanceOrder 是下单时抵扣
	BalanceOrder BalanceKind = "order"
	// BalanceRefund 是订单取消后退回
	BalanceRefund BalanceKind = "refund"
	// BalancePayment 是存入余额的收款，如多付的部分
	BalancePayment BalanceKind = "payment"
	// BalanceSurplus 是更换套餐时超出新套餐价格的剩余价值
	BalanceSurplus    BalanceKind = "surplus"
	BalanceCommission BalanceKind = "commission"
	// BalanceTransfer 是佣金转入余额，两个账户各记一笔
	BalanceTransfer BalanceKind = "transfer"
	BalanceWithdraw BalanceKind = "withdraw"
	BalanceGiftCard BalanceKind = "gift_card"
)

// BalanceChange 是一次余额变动，金额单位为分。
type BalanceChange struct {
	UserID  int64
	Account Account
	Kind    BalanceKind
	// Amount 为负数表示扣除
	Amount int64
	// Ref 是关联的订单号、礼品卡等
	Ref string
	// OperatorID 是执行操作的管理员，其他来源为 nil
	OperatorID *int64
	Note       string
}

var errInsufficientBalance = httpx.Conflict("余额不足")

// Apply 修改余额并写入流水，所有余额变动都经过这里。q 必须属于事务，加锁顺序与锁定用户相同；
// 金额为 0 时什么也不做，不够扣除时返回 409。
func (c BalanceChange) Apply(ctx context.Context, q *db.Queries) error {
	if c.Amount == 0 {
		return nil
	}
	change := db.ChangeBalanceParams{ID: c.UserID}
	switch c.Account {
	case AccountBalance:
		change.Balance = c.Amount
	case AccountCommission:
		change.Commission = c.Amount
	default:
		panic("未知余额账户：" + string(c.Account))
	}
	n, err := q.ChangeBalance(ctx, change)
	if err != nil {
		return err
	}
	if n == 0 {
		return errInsufficientBalance
	}
	return q.LogBalance(ctx, db.LogBalanceParams{
		UserID: c.UserID, Account: string(c.Account), Kind: string(c.Kind), Amount: c.Amount, Ref: c.Ref,
		OperatorID: c.OperatorID, Note: c.Note,
	})
}

// maxBalance 是管理员可以设置的余额上限，1 亿元。
const maxBalance = 10_000_000_000

var errBalanceRange = httpx.Invalid("金额应在 0 到 1 亿元之间")

// AdjustBalanceInput 是管理员对余额的调整。
type AdjustBalanceInput struct {
	Account Account `json:"account"`
	Amount  int64   `json:"amount"`
	// Current 是管理员看到的余额，与实际不符时不调整，重复提交也不会重复生效
	Current int64  `json:"current"`
	Note    string `json:"note"`
}

// AdjustBalance 由管理员 operator 增减用户的余额或佣金余额。
func (a *Accounts) AdjustBalance(ctx context.Context, operator Actor, id int64, in AdjustBalanceInput) error {
	if in.Account != AccountBalance && in.Account != AccountCommission {
		return httpx.Invalid("余额类型不正确")
	}
	if in.Amount == 0 {
		return httpx.Invalid("请填写调整金额")
	}
	if in.Amount > maxBalance || in.Amount < -maxBalance {
		return errBalanceRange
	}
	if err := normalizeText("备注", &in.Note, maxNote); err != nil {
		return err
	}
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := operator.lock(ctx, q, id)
		if err != nil {
			return err
		}
		current := user.Balance
		if in.Account == AccountCommission {
			current = user.CommissionBalance
		}
		if current != in.Current {
			return httpx.Conflict("余额刚发生变化，请确认后重新提交")
		}
		if current+in.Amount > maxBalance {
			return errBalanceRange
		}
		return BalanceChange{
			UserID: id, Account: in.Account, Kind: BalanceByAdmin, Amount: in.Amount, OperatorID: &operator.UserID, Note: in.Note,
		}.Apply(ctx, q)
	})
}

// BalanceLogs 返回用户的余额流水，新的在前。
func (a *Accounts) BalanceLogs(ctx context.Context, userID int64, page httpx.Page) ([]db.ListBalanceLogsRow, int64, error) {
	total, err := a.store.CountBalanceLogs(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := a.store.ListBalanceLogs(ctx, db.ListBalanceLogsParams{UserID: userID, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}
