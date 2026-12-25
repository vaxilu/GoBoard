package admin

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type order struct {
	ID      int64  `json:"id"`
	OrderNo string `json:"order_no"`
	// UserID 在用户删除后为 null，Email 是删除时的邮箱
	UserID         *int64              `json:"user_id"`
	Email          string              `json:"email"`
	PlanID         int64               `json:"plan_id"`
	PlanName       string              `json:"plan_name"`
	Type           billing.OrderType   `json:"type"`
	Period         billing.Period      `json:"period"`
	Status         billing.OrderStatus `json:"status"`
	Price          int64               `json:"price"`
	CouponDiscount int64               `json:"coupon_discount"`
	UserDiscount   int64               `json:"user_discount"`
	SurplusAmount  int64               `json:"surplus_amount"`
	SurplusCredit  int64               `json:"surplus_credit"`
	BalanceAmount  int64               `json:"balance_amount"`
	TotalAmount    int64               `json:"total_amount"`
	HandlingAmount int64               `json:"handling_amount"`
	// Credited 是收款中存入用户余额的部分，如金额不足的付款
	Credited int64 `json:"credited"`
	// InviterID 在邀请人删除后为 null
	InviterID        *int64     `json:"inviter_id"`
	InviterEmail     *string    `json:"inviter_email"`
	CommissionStatus *string    `json:"commission_status"`
	CommissionAmount int64      `json:"commission_amount"`
	CommissionPaid   int64      `json:"commission_paid"`
	CreatedAt        time.Time  `json:"created_at"`
	PaidAt           *time.Time `json:"paid_at"`
	CompletedAt      *time.Time `json:"completed_at"`
}

func newOrder(r *db.OrdersByIDsRow) order {
	o := &r.Order
	out := order{
		ID: o.ID, OrderNo: o.OrderNo, UserID: o.UserID, Email: r.Email, PlanID: o.PlanID, PlanName: o.PlanName, Type: o.Type,
		Period: o.Period, Status: o.Status, Price: o.Price, CouponDiscount: o.CouponDiscount, UserDiscount: o.UserDiscount,
		SurplusAmount: o.SurplusAmount, SurplusCredit: o.SurplusCredit, BalanceAmount: o.BalanceAmount,
		TotalAmount: o.TotalAmount, HandlingAmount: o.HandlingAmount, Credited: r.Credited,
		CommissionAmount: o.CommissionAmount, CommissionPaid: o.CommissionPaid,
		CreatedAt: o.CreatedAt, PaidAt: o.PaidAt, CompletedAt: o.CompletedAt,
	}
	if r.InviterEmail.Valid {
		out.InviterID, out.InviterEmail = o.InviterID, &r.InviterEmail.String
	}
	if o.CommissionStatus.Valid {
		out.CommissionStatus = &o.CommissionStatus.String
	}
	return out
}

// queryList 读取逗号分隔的参数。
func queryList[T ~string](c *gin.Context, name string) []T {
	var out []T
	for s := range strings.SplitSeq(c.Query(name), ",") {
		if s != "" {
			out = append(out, T(s))
		}
	}
	return out
}

// queryIDs 读取逗号分隔的 ID，格式不正确时返回 invalid。
func queryIDs(c *gin.Context, name string, invalid error) (ids []int64, err error) {
	for _, s := range queryList[string](c, name) {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, invalid
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func newOrderFilter(c *gin.Context) (f service.OrderFilter, err error) {
	f = service.OrderFilter{
		Query: c.Query("q"), Types: queryList[billing.OrderType](c, "type"), Periods: queryList[billing.Period](c, "period"),
		Statuses: queryList[billing.OrderStatus](c, "status"), HasCommission: c.Query("has_commission") == "true",
		CommissionStatuses: queryList[service.CommissionStatus](c, "commission_status"), Inviter: c.Query("inviter"),
	}
	if sort := c.Query("sort"); sort != "" {
		var descending bool
		f.Sort, descending = strings.CutPrefix(sort, "-")
		f.Ascending = !descending
	}
	if f.PlanIDs, err = queryIDs(c, "plan_id", httpx.Invalid("套餐不正确")); err != nil {
		return f, err
	}
	if f.PaymentIDs, err = queryIDs(c, "payment_id", httpx.Invalid("支付方式不正确")); err != nil {
		return f, err
	}
	if s := c.Query("user_id"); s != "" {
		if f.UserID, err = strconv.ParseInt(s, 10, 64); err != nil {
			return f, httpx.Invalid("用户不正确")
		}
	}
	if f.From, err = queryTime(c, "from"); err != nil {
		return f, err
	}
	f.To, err = queryTime(c, "to")
	return f, err
}

func (h *Handler) listOrders(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter, err := newOrderFilter(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Orders.List(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]order, len(rows))
	for i := range rows {
		items[i] = newOrder(&rows[i])
	}
	return httpx.List[order]{Items: items, Total: total}, nil
}

type orderDetail struct {
	order
	// Sources 是参与折抵的旧订单
	Sources      []orderSource `json:"sources"`
	Transactions []transaction `json:"transactions"`
	PaymentID    *int64        `json:"payment_id"`
	// PaymentName 是所选支付方式的名称，没有选择或已删除时为空
	PaymentName string `json:"payment_name"`
	// Commissions 是已发放的各级佣金
	Commissions []orderCommission `json:"commissions"`
}

type orderSource struct {
	ID       int64          `json:"id"`
	OrderNo  string         `json:"order_no"`
	PlanName string         `json:"plan_name"`
	Period   billing.Period `json:"period"`
	// Value 是用户为该订单付出的金额
	Value int64 `json:"value"`
}

type transaction struct {
	// PaymentID 为 null 表示由管理员标记收款
	PaymentID     *int64 `json:"payment_id"`
	PaymentName   string `json:"payment_name"`
	TransactionNo string `json:"transaction_no"`
	Amount        int64  `json:"amount"`
	// Credited 是其中存入余额的金额
	Credited  int64     `json:"credited"`
	Usage     string    `json:"usage"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) getOrder(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	d, err := h.Orders.Detail(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	out := orderDetail{
		order: newOrder(&d.OrdersByIDsRow), Sources: make([]orderSource, len(d.Sources)),
		Transactions: make([]transaction, len(d.Transactions)), Commissions: make([]orderCommission, len(d.Commissions)), PaymentID: d.Order.PaymentID,
	}
	name := func(id *int64) string {
		if id == nil {
			return ""
		}
		return d.PaymentNames[*id]
	}
	out.PaymentName = name(d.Order.PaymentID)
	for i := range d.Sources {
		s := &d.Sources[i]
		out.Sources[i] = orderSource{s.ID, s.OrderNo, s.PlanName, s.Period, service.OrderValue(s)}
	}
	for i, t := range d.Transactions {
		out.Transactions[i] = transaction{t.PaymentID, name(t.PaymentID), t.TransactionNo, t.Amount, t.Credited, t.UsageType, t.CreatedAt}
	}
	for i, r := range d.Commissions {
		out.Commissions[i] = orderCommission{Level: r.Level, UserID: r.UserID, Amount: r.Amount, CreatedAt: r.CreatedAt}
		if r.Email.Valid {
			out.Commissions[i].Email = &r.Email.String
		}
	}
	return out, nil
}

func (h *Handler) assignOrder(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.AssignInput](c)
	if err != nil {
		return nil, err
	}
	no, err := h.Orders.Assign(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"order_no": no}, nil
}

func (h *Handler) payOrder(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Orders.MarkPaid(c.Request.Context(), session.ActorOf(c), id)
}

func (h *Handler) cancelOrder(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Orders.Cancel(c.Request.Context(), id)
}
