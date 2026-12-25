package service

import (
	"context"
	"slices"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// UserOrder 是用户的一个订单。
type UserOrder struct {
	db.Order
	Plan db.Plan
	// Sources 是参与折抵的旧订单
	Sources      []db.Order
	Transactions []db.PaymentTransaction
	// PaymentName 是所选支付方式的名称，没有选择或已删除时为空
	PaymentName string
}

// UserOrders 返回用户的订单，status 为空表示不限。
func (o *Orders) UserOrders(ctx context.Context, userID int64, status billing.OrderStatus, page httpx.Page) ([]db.Order, int64, error) {
	if status != "" && !status.Valid() {
		return nil, 0, httpx.Invalid("订单状态不正确")
	}
	total, err := o.store.CountUserOrders(ctx, db.CountUserOrdersParams{UserID: &userID, Status: status})
	if err != nil {
		return nil, 0, err
	}
	rows, err := o.store.ListUserOrders(ctx, db.ListUserOrdersParams{
		UserID: &userID, Status: status, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// ByNo 返回用户自己的订单，他人的订单视为不存在。
func (o *Orders) ByNo(ctx context.Context, userID int64, orderNo string) (*db.Order, error) {
	if !validOrderNo(orderNo) {
		return nil, httpx.ErrNotFound
	}
	order, err := o.store.UserOrder(ctx, db.UserOrderParams{OrderNo: orderNo, UserID: &userID})
	return &order, notFound(err)
}

func (o *Orders) UserOrder(ctx context.Context, userID int64, orderNo string) (*UserOrder, error) {
	order, err := o.ByNo(ctx, userID, orderNo)
	if err != nil {
		return nil, err
	}
	out := &UserOrder{Order: *order}
	if out.Plan, err = o.store.PlanByID(ctx, order.PlanID); err != nil {
		return nil, err
	}
	if out.Sources, err = o.store.OrderSources(ctx, order.ID); err != nil {
		return nil, err
	}
	if out.Transactions, err = o.store.OrderTransactions(ctx, order.ID); err != nil {
		return nil, err
	}
	names, err := o.paymentNames(ctx, order.PaymentID)
	if order.PaymentID != nil {
		out.PaymentName = names[*order.PaymentID]
	}
	return out, err
}

// Received 返回订单已收到的在线付款总额。
func (o *Orders) Received(ctx context.Context, orderID int64) (int64, error) {
	return o.store.OrderReceivedAmount(ctx, orderID)
}

// paymentNames 返回支付方式的名称，已删除的不包含在内。
func (o *Orders) paymentNames(ctx context.Context, ids ...*int64) (map[int64]string, error) {
	var known []int64
	for _, id := range ids {
		if id != nil {
			known = append(known, *id)
		}
	}
	if len(known) == 0 {
		return nil, nil
	}
	rows, err := o.store.PaymentNames(ctx, known)
	out := make(map[int64]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out, err
}

// CancelByNo 取消用户自己的订单。
func (o *Orders) CancelByNo(ctx context.Context, userID int64, orderNo string) error {
	order, err := o.ByNo(ctx, userID, orderNo)
	if err != nil {
		return err
	}
	return o.Cancel(ctx, order.ID)
}

// OrderFilter 是管理端的筛选条件，零值表示不限。
type OrderFilter struct {
	// Query 匹配订单号、商户订单号和支付平台流水号的开头，以及用户邮箱的一部分
	Query      string
	Types      []billing.OrderType
	Periods    []billing.Period
	Statuses   []billing.OrderStatus
	PlanIDs    []int64
	PaymentIDs []int64
	UserID     int64
	// Inviter 是邀请人的完整邮箱
	Inviter string
	// From、To 限定创建时间，不含 To
	From, To *time.Time
	// HasCommission 限定已收款且有佣金的订单，不论是否已发放
	HasCommission      bool
	CommissionStatuses []CommissionStatus
	Sort               string
	Ascending          bool
}

// orderSorts 是可以排序的字段对应的列，创建时间与 id 的顺序一致。
var orderSorts = map[string]string{
	"": "id", "created_at": "id", "total_amount": "total_amount", "commission_amount": "commission_amount", "paid_at": "paid_at",
}

// orderQuery 拼装订单的筛选条件，值全部走参数。
type orderQuery struct {
	table   string
	clauses []string
	args    []any
}

// foundOrders 是搜索到的订单。各来源分别使用自己的索引，写成 OR 会扫描全部订单；
// 各种单号因此只匹配开头，用户的邮箱先在用户表里查找，已删除用户的邮箱保存在订单上。
const foundOrders = `(SELECT id FROM orders WHERE order_no LIKE ?
	UNION SELECT order_id FROM payment_checkout WHERE checkout_no LIKE ?
	UNION SELECT order_id FROM payment_transaction WHERE transaction_no LIKE ? AND payment_id IS NOT NULL
	UNION SELECT orders.id FROM user JOIN orders ON orders.user_id = user.id WHERE user.email LIKE ?
	UNION SELECT id FROM orders WHERE user_id IS NULL AND user_email LIKE ?) found JOIN orders USING (id)`

func (q *orderQuery) add(clause string, args ...any) {
	q.clauses = append(q.clauses, clause)
	q.args = append(q.args, args...)
}

func (q *orderQuery) in[T any](column string, values []T) {
	if len(values) == 0 {
		return
	}
	for _, v := range values {
		q.args = append(q.args, v)
	}
	q.clauses = append(q.clauses, column+" IN (?"+strings.Repeat(",?", len(values)-1)+")")
}

func (q *orderQuery) from() string {
	return " FROM " + q.table + " WHERE " + strings.Join(q.clauses, " AND ")
}

func (f *OrderFilter) query() (*orderQuery, error) {
	for _, t := range f.Types {
		if !t.Valid() {
			return nil, httpx.Invalid("订单类型不正确")
		}
	}
	for _, p := range f.Periods {
		if !p.Valid() {
			return nil, httpx.Invalid("计费周期不正确")
		}
	}
	for _, s := range f.Statuses {
		if !s.Valid() {
			return nil, httpx.Invalid("订单状态不正确")
		}
	}
	for _, s := range f.CommissionStatuses {
		if !s.valid() {
			return nil, httpx.Invalid("佣金状态不正确")
		}
	}
	q := &orderQuery{table: "orders", clauses: []string{"TRUE"}}
	if text := strings.TrimSpace(f.Query); text != "" {
		escaped := likeEscaper.Replace(text)
		email := "%" + strings.ToLower(escaped) + "%"
		// 子查询在条件之前，参数也必须最先加入
		no := strings.ToUpper(escaped) + "%"
		q.table, q.args = foundOrders, []any{no, no, escaped + "%", email, email}
	}
	q.in("type", f.Types)
	q.in("period", f.Periods)
	q.in("status", f.Statuses)
	q.in("plan_id", f.PlanIDs)
	q.in("payment_id", f.PaymentIDs)
	q.in("commission_status", f.CommissionStatuses)
	if f.UserID != 0 {
		q.add("user_id = ?", f.UserID)
	}
	if email := strings.TrimSpace(f.Inviter); email != "" {
		q.add("inviter_id = (SELECT id FROM user WHERE email = ?)", strings.ToLower(email))
	}
	if f.From != nil {
		q.add("created_at >= ?", f.From.UTC())
	}
	if f.To != nil {
		q.add("created_at < ?", f.To.UTC())
	}
	if f.HasCommission {
		q.add("commission_amount > 0 AND status IN (?,?,?)", billing.OrderProcessing, billing.OrderCompleted, billing.OrderSurplused)
	}
	return q, nil
}

// List 返回管理端的订单列表。
func (o *Orders) List(ctx context.Context, f OrderFilter, page httpx.Page) ([]db.OrdersByIDsRow, int64, error) {
	column, ok := orderSorts[f.Sort]
	if !ok {
		return nil, 0, httpx.Invalid("排序字段不正确")
	}
	// 订单号和邮箱列只含 ASCII，其他字符不可能匹配，直接查询会触发字符集冲突
	if !isVisibleASCII(strings.TrimSpace(f.Query)) || !isVisibleASCII(strings.TrimSpace(f.Inviter)) {
		return nil, 0, nil
	}
	q, err := f.query()
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := o.store.DB.QueryRowContext(ctx, "SELECT COUNT(*)"+q.from(), q.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	direction := " DESC"
	if f.Ascending {
		direction = " ASC"
	}
	ids, err := o.ids(ctx, "SELECT id"+q.from()+" ORDER BY "+column+direction+", id"+direction+" LIMIT ? OFFSET ?",
		append(q.args, page.Limit, page.Offset)...)
	if err != nil || len(ids) == 0 {
		return nil, total, err
	}
	rows, err := o.store.OrdersByIDs(ctx, ids)
	slices.SortFunc(rows, func(a, b db.OrdersByIDsRow) int {
		return slices.Index(ids, a.Order.ID) - slices.Index(ids, b.Order.ID)
	})
	return rows, total, err
}

func (o *Orders) ids(ctx context.Context, query string, args ...any) ([]int64, error) {
	rows, err := o.store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// OrderDetail 是管理端的订单详情。
type OrderDetail struct {
	db.OrdersByIDsRow
	Sources      []db.Order
	Transactions []db.PaymentTransaction
	// PaymentNames 是所选支付方式与各笔收款所用支付方式的名称，已删除的不包含在内
	PaymentNames map[int64]string
	// Commissions 是已发放的各级佣金
	Commissions []db.OrderCommissionsRow
}

func (o *Orders) Detail(ctx context.Context, id int64) (*OrderDetail, error) {
	rows, err := o.store.OrdersByIDs(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, httpx.ErrNotFound
	}
	out := &OrderDetail{OrdersByIDsRow: rows[0]}
	if out.Sources, err = o.store.OrderSources(ctx, id); err != nil {
		return nil, err
	}
	if out.Transactions, err = o.store.OrderTransactions(ctx, id); err != nil {
		return nil, err
	}
	payments := []*int64{out.Order.PaymentID}
	for _, t := range out.Transactions {
		payments = append(payments, t.PaymentID)
	}
	if out.PaymentNames, err = o.paymentNames(ctx, payments...); err != nil {
		return nil, err
	}
	out.Commissions, err = o.store.OrderCommissions(ctx, id)
	return out, err
}
