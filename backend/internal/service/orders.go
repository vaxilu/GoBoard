package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// OrderTTL 是订单等待支付的时间，超过后自动取消。
const OrderTTL = 2 * time.Hour

const jobOpenOrder = "order.open"

type openOrderJob struct {
	OrderID int64 `json:"order_id"`
}

// Orders 负责下单、收款、取消和开通。
type Orders struct {
	store    *store.Store
	settings *SettingsStore
	resets   *Resets
	jobs     *Jobs
	coupons  codeGuard
	public   publicOffers
	// received 在收款入账的事务内依次执行
	received []func(ctx context.Context, q *db.Queries, r PaymentReceived) error
}

func NewOrders(s *store.Store, settings *SettingsStore, resets *Resets, jobs *Jobs) *Orders {
	o := &Orders{store: s, settings: settings, resets: resets, jobs: jobs, coupons: newCodeGuard()}
	jobs.Handle(jobOpenOrder, func(ctx context.Context, job openOrderJob) error { return o.open(ctx, job.OrderID) })
	return o
}

type OrderRequest struct {
	PlanID int64          `json:"plan_id"`
	Period billing.Period `json:"period"`
	// CouponCode 为空时不使用优惠券
	CouponCode string `json:"coupon_code"`
}

// ExpectedQuote 是用户确认的金额，与下单时的计算结果不符时不下单。
type ExpectedQuote struct {
	Type           billing.OrderType `json:"type"`
	Price          int64             `json:"price"`
	CouponDiscount int64             `json:"coupon_discount"`
	UserDiscount   int64             `json:"user_discount"`
	Surplus        int64             `json:"surplus_amount"`
}

type NewOrder struct {
	OrderRequest
	Expected ExpectedQuote `json:"expected"`
	// IdempotencyKey 由客户端为每次下单生成，重复提交时返回已有的订单，套餐、周期和优惠金额必须相同
	IdempotencyKey string `json:"idempotency_key"`
}

// Quote 是一次下单的计算结果。
type Quote struct {
	billing.Amounts
	Type billing.OrderType
	// ExpiredAt 是立即开通时的到期时间，nil 表示长期有效
	ExpiredAt *time.Time
	// ClearsTraffic 表示开通时清零已用流量
	ClearsTraffic bool

	user    *LockedUser
	plan    *db.Plan
	period  billing.Period
	sources []db.Order
	coupon  *db.Coupon
}

// AccountBalance 是用户下单前的余额。
func (q *Quote) AccountBalance() int64 { return q.user.Balance }

// matches 检查计算结果不比用户确认的差。价格和折扣相同时，应付金额只取决于折抵；
// 折抵随时间减少，因此允许比确认时少 1%。
func (q *Quote) matches(e ExpectedQuote) bool {
	return q.Type == e.Type && q.Price == e.Price && q.CouponDiscount == e.CouponDiscount && q.UserDiscount == e.UserDiscount && q.Surplus >= e.Surplus-(e.Surplus+99)/100
}

// guardCoupon 执行下单或预览，使用优惠券时限制输错的次数。
func (o *Orders) guardCoupon(userID int64, ip string, req OrderRequest, fn func() error) error {
	if req.CouponCode == "" {
		return fn()
	}
	return o.coupons.try(userID, ip, errInvalidCoupon, fn)
}

// Preview 计算下单金额，不保存订单。
func (o *Orders) Preview(ctx context.Context, userID int64, ip string, req OrderRequest) (quote *Quote, err error) {
	err = o.guardCoupon(userID, ip, req, func() error {
		return o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
			user, err := LockUserForPlan(ctx, q, userID, req.PlanID)
			if err != nil {
				return notFound(err)
			}
			quote, err = o.quote(ctx, q, user, req)
			return err
		})
	})
	return quote, err
}

// Create 下单并返回订单号。应付金额为 0 时直接开通。
func (o *Orders) Create(ctx context.Context, userID int64, ip string, in NewOrder) (orderNo string, err error) {
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 64 || !isVisibleASCII(in.IdempotencyKey) {
		return "", httpx.ErrBadRequest
	}
	err = o.guardCoupon(userID, ip, in.OrderRequest, func() error {
		orderNo, err = o.create(ctx, userID, in)
		return err
	})
	return orderNo, err
}

func (o *Orders) create(ctx context.Context, userID int64, in NewOrder) (orderNo string, err error) {
	err = o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := LockUserForPlan(ctx, q, userID, in.PlanID)
		if err != nil {
			return notFound(err)
		}
		existing, err := q.OrderByKey(ctx, db.OrderByKeyParams{UserID: &userID, IdempotencyKey: sql.NullString{String: in.IdempotencyKey, Valid: true}})
		if err == nil {
			if existing.PlanID != in.PlanID || existing.Period != in.Period || existing.CouponDiscount != in.Expected.CouponDiscount {
				return httpx.Conflict("该订单已提交过，请刷新页面后重试")
			}
			orderNo = existing.OrderNo
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		quote, err := o.quote(ctx, q, user, in.OrderRequest)
		if err != nil {
			return err
		}
		if err := requireNoUnfinished(ctx, q, userID); err != nil {
			return err
		}
		if !quote.matches(in.Expected) {
			return httpx.New(http.StatusConflict, "quote_changed", "订单金额已更新，请确认后重新提交")
		}
		orderNo, err = o.save(ctx, q, quote, in.IdempotencyKey)
		return err
	})
	return orderNo, err
}

// quote 检查能否购买并计算金额。用户和套餐必须已由 LockUserForPlan 锁定，
// 套餐的独占锁使同一套餐的下单依次检查剩余名额。
func (o *Orders) quote(ctx context.Context, q *db.Queries, user *LockedUser, req OrderRequest) (*Quote, error) {
	plan := user.Plans[req.PlanID]
	if plan == nil {
		return nil, missingPlan(sql.ErrNoRows)
	}
	price, ok := plan.Prices[req.Period]
	if !ok {
		return nil, httpx.Invalid("该套餐不提供所选周期")
	}
	occupied, err := q.PlanOccupancy(ctx, plan.ID)
	if err != nil {
		return nil, err
	}
	settings, now := o.settings.Get(), time.Now()
	offer := settings.offer(*plan, occupied, &user.User, now)
	if req.Period == billing.ResetTraffic {
		if !offer.Resettable {
			return nil, httpx.Conflict("只能为使用中的套餐购买流量重置包")
		}
	} else if err := offer.Availability.err(); err != nil {
		return nil, err
	}
	quote, err := settings.newQuote(user, &offer, req.Period, now)
	if err != nil {
		return nil, err
	}
	var surplusAmount int64
	if quote.Type == billing.OrderChange && settings.Subscribe.SurplusEnabled {
		surplusAmount, quote.sources, err = o.surplusOf(ctx, q, user, now)
		if err != nil {
			return nil, err
		}
	}
	var couponDiscount int64
	if req.CouponCode != "" {
		if quote.coupon, couponDiscount, err = user.useCoupon(ctx, q, req, price, now); err != nil {
			return nil, err
		}
	}
	quote.Amounts = billing.NewAmounts(price, couponDiscount, user.Discount, surplusAmount, user.Balance)
	return quote, nil
}

var errExpiryLimit = httpx.Conflict("有效期已达上限，不能继续延长")

// newQuote 计算订单类型和开通后的结果，不含金额。
func (s *Settings) newQuote(user *LockedUser, offer *PlanOffer, period billing.Period, now time.Time) (*Quote, error) {
	quote := &Quote{Type: offer.OrderType(period), user: user, plan: &offer.Plan, period: period}
	_, quote.ExpiredAt, quote.ClearsTraffic = s.activation(&user.User, quote.Type, offer.ID, period, now)
	if quote.ExpiredAt != nil && quote.ExpiredAt.Year() > maxExpiryYear {
		return nil, errExpiryLimit
	}
	return quote, nil
}

// AssignInput 是管理员为用户创建的订单。
type AssignInput struct {
	Email       string         `json:"email"`
	PlanID      int64          `json:"plan_id"`
	Period      billing.Period `json:"period"`
	TotalAmount int64          `json:"total_amount"`
}

// Assign 由管理员按指定金额创建订单，不检查套餐是否可售，也不使用优惠券，不计算折扣、折抵和余额。
func (o *Orders) Assign(ctx context.Context, operator Actor, in AssignInput) (orderNo string, err error) {
	if !in.Period.Valid() {
		return "", httpx.Invalid("计费周期不正确")
	}
	if in.TotalAmount < 0 || in.TotalAmount > billing.MaxAmount {
		return "", httpx.Invalid("金额应在 0 到 1 亿元之间")
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return "", err
	}
	target, err := o.store.UserByEmail(ctx, email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", httpx.Invalid("用户不存在")
	}
	if err != nil {
		return "", err
	}
	err = o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := LockUserForPlan(ctx, q, target.ID, in.PlanID)
		if err != nil {
			return notFound(err)
		}
		plan := user.Plans[in.PlanID]
		if plan == nil {
			return missingPlan(sql.ErrNoRows)
		}
		if err := requireNoUnfinished(ctx, q, user.ID); err != nil {
			return err
		}
		settings, now := o.settings.Get(), time.Now()
		offer := settings.offer(*plan, 0, &user.User, now)
		if in.Period == billing.ResetTraffic && !offer.Current {
			return httpx.Conflict("只能为用户当前的套餐分配流量重置包")
		}
		quote, err := settings.newQuote(user, &offer, in.Period, now)
		if err != nil {
			return err
		}
		quote.Amounts = billing.NewAmounts(in.TotalAmount, 0, nil, 0, 0)
		if orderNo, err = o.save(ctx, q, quote, ""); err != nil {
			return err
		}
		// 写入订单会锁定邀请人，之后才能确认会话
		return operator.confirm(ctx, q)
	})
	return orderNo, err
}

// requireNoUnfinished 检查用户没有待支付或开通中的订单，用户必须已锁定。
func requireNoUnfinished(ctx context.Context, q *db.Queries, userID int64) error {
	orders, err := q.LockUnfinishedOrders(ctx, &userID)
	if err == nil && len(orders) > 0 {
		return httpx.Conflict("有未完成的订单，请先支付或取消")
	}
	return err
}

// save 扣除余额与优惠券的次数并保存订单，应付金额为 0 时安排开通。key 是幂等键，没有时为空。
func (o *Orders) save(ctx context.Context, q *db.Queries, quote *Quote, key string) (string, error) {
	user, a := quote.user, quote.Amounts
	params := db.CreateOrderParams{
		OrderNo: newOrderNo(), UserID: &user.ID, UserEmail: user.Email, PlanID: quote.plan.ID, PlanName: quote.plan.Name,
		IdempotencyKey: sql.NullString{String: key, Valid: key != ""},
		Type:           quote.Type, Period: quote.period, Status: billing.OrderPending, Price: a.Price, CouponDiscount: a.CouponDiscount,
		UserDiscount: a.UserDiscount, SurplusAmount: a.Surplus, SurplusCredit: a.SurplusCredit, BalanceAmount: a.Balance,
		TotalAmount: a.Total,
	}
	if quote.coupon != nil {
		params.CouponID = &quote.coupon.ID
		if err := q.UseCoupon(ctx, quote.coupon.ID); err != nil {
			return "", err
		}
	}
	if a.Total == 0 {
		now := time.Now().UTC().Truncate(time.Second)
		params.Status, params.PaidAt = billing.OrderProcessing, &now
	}
	if err := o.addCommission(ctx, q, &user.User, &params); err != nil {
		return "", err
	}
	id, err := q.CreateOrder(ctx, params)
	if err != nil {
		return "", err
	}
	for i := range quote.sources {
		if err := q.AddOrderSurplus(ctx, db.AddOrderSurplusParams{OrderID: id, SourceID: quote.sources[i].ID}); err != nil {
			return "", err
		}
	}
	err = BalanceChange{UserID: user.ID, Account: AccountBalance, Kind: BalanceOrder, Amount: -a.Balance, Ref: params.OrderNo}.Apply(ctx, q)
	if err == nil && a.Total == 0 {
		err = o.enqueueOpen(ctx, q, id)
	}
	return params.OrderNo, err
}

// newOrderNo 由下单时间和 60 位随机数组成，便于对账且无法猜测。
func newOrderNo() string { return time.Now().Format("20060102150405") + rand.Text()[:12] }

func (o *Orders) enqueueOpen(ctx context.Context, q *db.Queries, id int64) error {
	return o.jobs.Enqueue(ctx, q, jobOpenOrder, openOrderJob{OrderID: id}, JobOptions{Key: fmt.Sprint(id)})
}

// lock 依次锁定用户和订单。用户已删除时返回的用户为 nil。
func (o *Orders) lock(ctx context.Context, q *db.Queries, id int64) (user *db.User, order *db.Order, err error) {
	if user, err = o.lockUser(ctx, q, id); err != nil {
		return nil, nil, err
	}
	row, err := q.LockOrder(ctx, id)
	return user, &row, err
}

// lockUser 锁定订单的用户，用户已删除时返回 nil。
func (o *Orders) lockUser(ctx context.Context, q *db.Queries, id int64) (*db.User, error) {
	row, err := q.OrderByID(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	if row.UserID == nil {
		return nil, nil
	}
	user, err := q.LockUser(ctx, *row.UserID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, store.ErrRetry
	}
	return &user, err
}

// Payment 是支付平台确认的一笔收款。
type Payment struct {
	OrderNo string
	// PaymentID 是支付方式的 ID
	PaymentID int64
	// Gateway 是支付平台的代码，TransactionNo 是平台的流水号，一起用于识别同一订单的重复通知
	Gateway, TransactionNo string
	// Amount 是实付金额，Handling 是付款入口包含的手续费，单位分
	Amount, Handling int64
}

// 到账金额的用途，写入 payment_transaction.usage_type。
const (
	paidForOrder  = "order"
	paidToBalance = "balance"
	// paidUnclaimed 表示用户已删除，需要人工退款
	paidUnclaimed = "unclaimed"
)

// manualTransaction 是管理员标记收款时的流水号。
const manualTransaction = "manual"

// errKnownPayment 表示同一流水已经入账。
var errKnownPayment = errors.New("重复的支付通知")

// PaymentReceived 是一笔新入账的在线收款，不包括重复的通知和管理员标记的收款。
type PaymentReceived struct {
	Payment
	// Credited 是其中存入用户余额的金额，Usage 是用途
	Credited int64
	Usage    string
}

// OnPaymentReceived 注册收款后的操作，启动时调用。fn 在入账的事务内执行，只应调用 Jobs.Enqueue 安排任务，
// 任务随事务提交，因此不会遗漏或重复；返回错误会使入账回滚并由支付平台重试。
func (o *Orders) OnPaymentReceived(fn func(ctx context.Context, q *db.Queries, r PaymentReceived) error) {
	o.received = append(o.received, fn)
}

// Pay 处理已通过验签的收款，返回 nil 时应向支付平台应答成功。同一笔流水只入账一次；
// 金额不足、订单已取消或已支付过时，实付金额存入用户余额，多付的部分同样存入余额。
func (o *Orders) Pay(ctx context.Context, p Payment) error {
	err := o.pay(ctx, p)
	if errors.Is(err, errKnownPayment) {
		return nil
	}
	if err != nil {
		slog.ErrorContext(ctx, "收款处理失败", "order", p.OrderNo, "payment", p.PaymentID, "transaction", p.TransactionNo,
			"amount", p.Amount, "err", err)
	}
	return err
}

func (o *Orders) pay(ctx context.Context, p Payment) error {
	if p.Gateway == "" || p.TransactionNo == "" || p.Amount <= 0 {
		return errors.New("收款信息不完整")
	}
	if !validOrderNo(p.OrderNo) {
		return httpx.ErrNotFound
	}
	found, err := o.store.OrderByNo(ctx, p.OrderNo)
	if err != nil {
		return notFound(err)
	}
	return o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, order, err := o.lock(ctx, q, found.ID)
		if err != nil {
			return err
		}
		usage, credited := paidToBalance, p.Amount
		switch order.Status {
		case billing.OrderPending:
			// 用户可能在先前打开的付款入口付款，手续费以该入口为准，而不是订单上最近一次的
			if excess := p.Amount - order.TotalAmount - p.Handling; excess >= 0 {
				usage, credited = paidForOrder, excess
			}
		case billing.OrderProcessing, billing.OrderCompleted, billing.OrderCancelled, billing.OrderSurplused:
		default:
			return fmt.Errorf("订单状态不正确：%s", order.Status)
		}
		if user == nil {
			usage, credited = paidUnclaimed, 0
		}
		err = q.CreatePaymentTransaction(ctx, db.CreatePaymentTransactionParams{
			OrderID: order.ID, PaymentID: &p.PaymentID, Gateway: sql.NullString{String: p.Gateway, Valid: true}, TransactionNo: p.TransactionNo, Amount: p.Amount, Credited: credited, UsageType: usage,
		})
		if store.IsDuplicate(err) {
			return errKnownPayment
		}
		if err != nil {
			return err
		}
		// 此前因金额不明等原因没有入账的同一笔款项，不再需要人工处理
		if err := q.ResolveUncredited(ctx, db.ResolveUncreditedParams{PaymentID: p.PaymentID, OrderNo: order.OrderNo, TransactionNo: p.TransactionNo}); err != nil {
			return err
		}
		for _, fn := range o.received {
			if err := fn(ctx, q, PaymentReceived{Payment: p, Credited: credited, Usage: usage}); err != nil {
				return err
			}
		}
		if usage != paidForOrder {
			o.store.AfterCommit(q, func() {
				slog.WarnContext(ctx, "收款未用于开通订单", "order", order.OrderNo, "status", order.Status, "amount", p.Amount, "usage", usage)
			})
		}
		if credited > 0 {
			err := BalanceChange{UserID: user.ID, Account: AccountBalance, Kind: BalancePayment, Amount: credited, Ref: order.OrderNo}.Apply(ctx, q)
			if err != nil {
				return err
			}
		}
		if usage != paidForOrder {
			return nil
		}
		return o.process(ctx, q, order.ID, &p.PaymentID, p.Handling)
	})
}

func (o *Orders) process(ctx context.Context, q *db.Queries, id int64, paymentID *int64, handling int64) error {
	now := time.Now().UTC().Truncate(time.Second)
	err := q.PayOrder(ctx, db.PayOrderParams{PaidAt: &now, PaymentID: paymentID, HandlingAmount: handling, ID: id})
	if err != nil {
		return err
	}
	return o.enqueueOpen(ctx, q, id)
}

// MarkPaid 由管理员确认已在线下收款。
func (o *Orders) MarkPaid(ctx context.Context, operator Actor, id int64) error {
	return o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := o.lockUser(ctx, q, id); err != nil {
			return err
		}
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		order, err := q.LockOrder(ctx, id)
		if err != nil {
			return err
		}
		if order.Status != billing.OrderPending {
			return errNotPending
		}
		err = q.CreatePaymentTransaction(ctx, db.CreatePaymentTransactionParams{
			OrderID: id, TransactionNo: manualTransaction, Amount: order.TotalAmount, UsageType: paidForOrder,
		})
		if err != nil {
			return err
		}
		return o.process(ctx, q, id, nil, 0)
	})
}

var errNotPending = httpx.Conflict("订单不是待支付状态")

// Cancel 取消待支付的订单，退回下单时占用的余额。
func (o *Orders) Cancel(ctx context.Context, id int64) error {
	return o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, order, err := o.lock(ctx, q, id)
		if err != nil {
			return err
		}
		if order.Status != billing.OrderPending {
			return errNotPending
		}
		if err := q.CancelOrder(ctx, id); err != nil {
			return err
		}
		return o.release(ctx, q, user, order)
	})
}

// release 归还取消的订单在下单时占用的资源。
func (o *Orders) release(ctx context.Context, q *db.Queries, user *db.User, order *db.Order) error {
	if user != nil {
		err := BalanceChange{UserID: user.ID, Account: AccountBalance, Kind: BalanceRefund, Amount: order.BalanceAmount, Ref: order.OrderNo}.Apply(ctx, q)
		if err != nil {
			return err
		}
	}
	return returnCoupon(ctx, q, order.CouponID)
}

// returnCoupon 退回取消的订单使用的优惠券次数，couponID 为 nil 时什么也不做。优惠券可能已删除。
func returnCoupon(ctx context.Context, q *db.Queries, couponID *int64) error {
	if couponID == nil {
		return nil
	}
	return q.ReturnCoupon(ctx, *couponID)
}

// orderBatch 是周期任务每次读取的订单数。
const orderBatch = 500

// eachOrder 按 ID 顺序对 list 分批查出的订单执行 act。单个订单失败不影响其他订单，最后一并返回错误。
func eachOrder(list func(afterID int64) ([]int64, error), act func(id int64) error) error {
	var (
		failed []error
		after  int64
	)
	for {
		ids, err := list(after)
		if err != nil || len(ids) == 0 {
			return errors.Join(append(failed, err)...)
		}
		for _, id := range ids {
			if err := act(id); err != nil {
				failed = append(failed, fmt.Errorf("订单 %d：%w", id, err))
			}
			after = id
		}
	}
}

// CancelOverdue 取消超时未支付的订单。
func (o *Orders) CancelOverdue(ctx context.Context, now time.Time) error {
	before := now.UTC().Add(-OrderTTL)
	return eachOrder(func(after int64) ([]int64, error) {
		return o.store.OverdueOrders(ctx, db.OverdueOrdersParams{CreatedAt: before, AfterID: after, Limit: orderBatch})
	}, func(id int64) error {
		// 期间已支付或取消的订单不需要处理
		if err := o.Cancel(ctx, id); !errors.Is(err, errNotPending) {
			return err
		}
		return nil
	})
}

// RetryStuck 为收款两小时后仍未开通的订单重新安排任务，此时原任务已用完重试次数或被删除。
func (o *Orders) RetryStuck(ctx context.Context, now time.Time) error {
	before := now.UTC().Add(-2 * time.Hour)
	return eachOrder(func(after int64) ([]int64, error) {
		return o.store.StuckOrders(ctx, db.StuckOrdersParams{PaidAt: &before, AfterID: after, Limit: orderBatch})
	}, func(id int64) error { return o.enqueueOpen(ctx, o.store.Queries, id) })
}

// addPeriod 返回从 from 起经过一个周期后的时间，按服务器时区计算月份。
func addPeriod(from time.Time, period billing.Period) *time.Time {
	at := billing.AddMonths(from.Local(), period.Months()).UTC().Truncate(time.Second)
	return &at
}

// activation 返回订单开通后开始与到期的时间，以及是否清零已用流量。
func (s *Settings) activation(user *db.User, orderType billing.OrderType, planID int64, period billing.Period, now time.Time) (from time.Time, expiredAt *time.Time, clears bool) {
	from, clears = now, true
	switch orderType {
	case billing.OrderResetTraffic:
		return from, user.ExpiredAt, true
	case billing.OrderNew:
	case billing.OrderRenewal, billing.OrderChange:
		active := user.ExpiredAt != nil && user.ExpiredAt.After(now)
		// 等待支付期间用户可能已被换到其他套餐，此时续费订单从现在起算
		if orderType == billing.OrderRenewal && user.PlanID != nil && *user.PlanID == planID {
			if active {
				from, clears = *user.ExpiredAt, s.Subscribe.ResetOnRenewal
			}
		} else if active {
			clears = s.Subscribe.ResetOnPlanChange
		}
	default:
		panic("未知订单类型：" + string(orderType))
	}
	if period == billing.Onetime {
		return from, nil, true
	}
	return from, addPeriod(from, period), clears
}

// open 开通已收款的订单。订单不是开通中时不做任何事，因此可以重复执行。
func (o *Orders) open(ctx context.Context, id int64) error {
	return o.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		found, err := q.OrderByID(ctx, id)
		if err != nil {
			return err
		}
		if found.UserID == nil {
			return Permanent(errors.New("用户已删除"))
		}
		user, err := LockUserWithPlans(ctx, q, *found.UserID, found.PlanID)
		if err != nil {
			return err
		}
		order, err := q.LockOrder(ctx, id)
		if err != nil {
			return err
		}
		if order.Status != billing.OrderProcessing {
			return nil
		}
		valid, err := o.surplusValid(ctx, q, user, &order)
		if err != nil {
			return err
		}
		if !valid {
			return o.refund(ctx, q, &user.User, &order)
		}
		if err := o.activate(ctx, q, user, &order); err != nil {
			return err
		}
		err = BalanceChange{UserID: user.ID, Account: AccountBalance, Kind: BalanceSurplus, Amount: order.SurplusCredit, Ref: order.OrderNo}.Apply(ctx, q)
		if err != nil {
			return err
		}
		if err := q.UseOrderSurplus(ctx, id); err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Second)
		return q.CompleteOrder(ctx, db.CompleteOrderParams{CompletedAt: &now, StartedAt: order.StartedAt, CarriedTraffic: user.Upload + user.Download, ID: id})
	})
}

// surplusValid 检查等待支付期间旧套餐的剩余价值是否仍与下单时相当。按下单时刻计算，时间流逝不影响结果；
// 继续使用产生的少量流量也不影响，减少超过 5% 且超过 1 元才算失效。
func (o *Orders) surplusValid(ctx context.Context, q *db.Queries, user *LockedUser, order *db.Order) (bool, error) {
	if order.SurplusAmount == 0 {
		return true, nil
	}
	amount, _, err := o.surplusOf(ctx, q, user, order.CreatedAt)
	return amount >= order.SurplusAmount-max(order.SurplusAmount/20, 100), err
}

// refund 取消已收款但不能开通的订单，用户付出的金额全部存入余额。这类订单的 paid_at 不为空。
func (o *Orders) refund(ctx context.Context, q *db.Queries, user *db.User, order *db.Order) error {
	transactions, err := q.OrderTransactions(ctx, order.ID)
	if err != nil {
		return err
	}
	var paid int64
	for _, t := range transactions {
		if t.UsageType == paidForOrder {
			paid += t.Amount - t.Credited
		}
	}
	if err := q.CreditOrderTransactions(ctx, order.ID); err != nil {
		return err
	}
	if err := q.CancelOrder(ctx, order.ID); err != nil {
		return err
	}
	err = BalanceChange{UserID: user.ID, Account: AccountBalance, Kind: BalanceRefund, Amount: paid, Ref: order.OrderNo}.Apply(ctx, q)
	if err != nil {
		return err
	}
	o.store.AfterCommit(q, func() {
		slog.WarnContext(ctx, "旧套餐的剩余价值已减少，订单取消并退回余额", "order", order.OrderNo, "surplus", order.SurplusAmount, "paid", paid)
	})
	return o.release(ctx, q, user, order)
}

// activate 按订单修改用户的套餐、到期时间和流量，用户及相关套餐必须已锁定。
func (o *Orders) activate(ctx context.Context, q *db.Queries, user *LockedUser, order *db.Order) error {
	if order.Type == billing.OrderResetTraffic {
		return o.resets.Reset(ctx, q, &user.User, user.Plan(), ResetReason{Source: ResetByPackage, Note: order.OrderNo})
	}
	settings, now := o.settings.Get(), time.Now()
	active := user.PlanID != nil && (user.ExpiredAt == nil || user.ExpiredAt.After(now))
	from, expiredAt, clears := settings.activation(&user.User, order.Type, order.PlanID, order.Period, now)
	startedAt := from.UTC().Truncate(time.Second)
	order.StartedAt = &startedAt
	reason := ResetReason{Source: ResetByOrder, Note: order.OrderNo}
	if !clears {
		// 补上已到时间但定时任务尚未执行的重置，之后才能改写下次时间
		reason = ResetReason{Source: ResetScheduled}
	}
	if clears || resetDue(now, user.NextResetAt, user.ExpiredAt) {
		if err := o.resets.Reset(ctx, q, &user.User, user.Plan(), reason); err != nil {
			return err
		}
	} else if err := settleGifts(ctx, q, &user.User); err != nil {
		return err
	}
	if !active {
		user.GiftTraffic, user.GiftDevices = 0, 0
	}
	user.PaidUntil = user.paidAfter(from, order.Period, now)
	// 等待支付期间被换到其他套餐的续费订单同样从现在起算
	if !from.After(now) && capUsage(&user.User, user.Plans[order.PlanID].TrafficLimit) {
		if err := saveUsage(ctx, q, &user.User); err != nil {
			return err
		}
	}
	return user.setPlan(ctx, q, settings, user.Plans[order.PlanID], expiredAt, now)
}

// detachOrders 在删除用户前处理其订单：取消待支付的订单，并保存邮箱。订单作为财务记录保留。
// 用户必须已在 q 的事务内锁定。
func detachOrders(ctx context.Context, q *db.Queries, user *db.User) error {
	orders, err := q.LockUnfinishedOrders(ctx, &user.ID)
	if err != nil {
		return err
	}
	// 先检查再修改：批量删除会跳过不能删除的用户，此时不能留下已取消的订单
	if slices.ContainsFunc(orders, func(o db.LockUnfinishedOrdersRow) bool { return o.Status == billing.OrderProcessing }) {
		return httpx.Conflict("该用户有开通中的订单，请稍后再试")
	}
	for _, order := range orders {
		if err := firstError(q.CancelOrder(ctx, order.ID), returnCoupon(ctx, q, order.CouponID)); err != nil {
			return err
		}
	}
	return q.SnapshotOrderEmail(ctx, db.SnapshotOrderEmailParams{UserEmail: user.Email, UserID: &user.ID})
}

// validOrderNo 排除不可能存在的订单号，其中非 ASCII 字符会触发数据库的字符集冲突。
func validOrderNo(s string) bool { return len(s) <= 32 && isVisibleASCII(s) }
