package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type order struct {
	OrderNo        string              `json:"order_no"`
	Type           billing.OrderType   `json:"type"`
	Period         billing.Period      `json:"period"`
	Status         billing.OrderStatus `json:"status"`
	PlanID         int64               `json:"plan_id"`
	PlanName       string              `json:"plan_name"`
	Price          int64               `json:"price"`
	CouponDiscount int64               `json:"coupon_discount"`
	UserDiscount   int64               `json:"user_discount"`
	SurplusAmount  int64               `json:"surplus_amount"`
	SurplusCredit  int64               `json:"surplus_credit"`
	BalanceAmount  int64               `json:"balance_amount"`
	TotalAmount    int64               `json:"total_amount"`
	HandlingAmount int64               `json:"handling_amount"`
	CreatedAt      time.Time           `json:"created_at"`
	// ExpiresAt 是自动取消的时间，只有待支付的订单有
	ExpiresAt   *time.Time `json:"expires_at"`
	PaidAt      *time.Time `json:"paid_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

func newOrder(o *db.Order) order {
	out := order{
		OrderNo: o.OrderNo, Type: o.Type, Period: o.Period, Status: o.Status, PlanID: o.PlanID, PlanName: o.PlanName,
		Price: o.Price, CouponDiscount: o.CouponDiscount, UserDiscount: o.UserDiscount, SurplusAmount: o.SurplusAmount,
		SurplusCredit: o.SurplusCredit, BalanceAmount: o.BalanceAmount, TotalAmount: o.TotalAmount,
		HandlingAmount: o.HandlingAmount, CreatedAt: o.CreatedAt, PaidAt: o.PaidAt, CompletedAt: o.CompletedAt,
	}
	if o.Status == billing.OrderPending {
		expires := o.CreatedAt.Add(service.OrderTTL)
		out.ExpiresAt = &expires
	}
	return out
}

func (h *Handler) listOrders(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Orders.UserOrders(c.Request.Context(), session.Current(c).ID, billing.OrderStatus(c.Query("status")), page)
	if err != nil {
		return nil, err
	}
	items := make([]order, len(rows))
	for i := range rows {
		items[i] = newOrder(&rows[i])
	}
	return httpx.List[order]{Items: items, Total: total}, nil
}

func (h *Handler) createOrder(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.NewOrder](c)
	if err != nil {
		return nil, err
	}
	no, err := h.Orders.Create(c.Request.Context(), session.Current(c).ID, c.ClientIP(), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"order_no": no}, nil
}

type orderPreview struct {
	Type           billing.OrderType `json:"type"`
	Price          int64             `json:"price"`
	CouponDiscount int64             `json:"coupon_discount"`
	UserDiscount   int64             `json:"user_discount"`
	SurplusAmount  int64             `json:"surplus_amount"`
	SurplusCredit  int64             `json:"surplus_credit"`
	BalanceAmount  int64             `json:"balance_amount"`
	TotalAmount    int64             `json:"total_amount"`
	// ExpiredAt、ClearsTraffic 是立即开通后的结果，ExpiredAt 为 null 表示长期有效
	ExpiredAt     *time.Time `json:"expired_at"`
	ClearsTraffic bool       `json:"clears_traffic"`
	// AccountBalance 是下单前的余额
	AccountBalance int64 `json:"account_balance"`
}

func (h *Handler) previewOrder(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.OrderRequest](c)
	if err != nil {
		return nil, err
	}
	q, err := h.Orders.Preview(c.Request.Context(), session.Current(c).ID, c.ClientIP(), in)
	if err != nil {
		return nil, err
	}
	return orderPreview{
		Type: q.Type, Price: q.Price, CouponDiscount: q.CouponDiscount, UserDiscount: q.UserDiscount, SurplusAmount: q.Surplus,
		SurplusCredit: q.SurplusCredit, BalanceAmount: q.Balance, TotalAmount: q.Total, ExpiredAt: q.ExpiredAt,
		ClearsTraffic: q.ClearsTraffic, AccountBalance: q.AccountBalance(),
	}, nil
}

type orderDetail struct {
	order
	TrafficLimit int64  `json:"traffic_limit"`
	SpeedLimit   *int32 `json:"speed_limit"`
	DeviceLimit  *int32 `json:"device_limit"`
	// Sources 是参与折抵的旧订单
	Sources      []orderSource `json:"sources"`
	Transactions []transaction `json:"transactions"`
	// PaymentName 是所选支付方式的名称，没有选择时为空
	PaymentName string `json:"payment_name"`
}

type transaction struct {
	Amount int64 `json:"amount"`
	// Credited 是其中存入余额的金额
	Credited  int64     `json:"credited"`
	CreatedAt time.Time `json:"created_at"`
}

type orderSource struct {
	OrderNo  string         `json:"order_no"`
	PlanName string         `json:"plan_name"`
	Period   billing.Period `json:"period"`
}

func (h *Handler) getOrder(c *gin.Context) (any, error) {
	o, err := h.Orders.UserOrder(c.Request.Context(), session.Current(c).ID, c.Param("no"))
	if err != nil {
		return nil, err
	}
	out := orderDetail{
		order: newOrder(&o.Order), TrafficLimit: o.Plan.TrafficLimit, SpeedLimit: o.Plan.SpeedLimit,
		DeviceLimit: o.Plan.DeviceLimit, Sources: make([]orderSource, len(o.Sources)),
		Transactions: make([]transaction, len(o.Transactions)), PaymentName: o.PaymentName,
	}
	for i, s := range o.Sources {
		out.Sources[i] = orderSource{s.OrderNo, s.PlanName, s.Period}
	}
	for i, t := range o.Transactions {
		out.Transactions[i] = transaction{t.Amount, t.Credited, t.CreatedAt}
	}
	return out, nil
}

func (h *Handler) orderStatus(c *gin.Context) (any, error) {
	o, err := h.Orders.ByNo(c.Request.Context(), session.Current(c).ID, c.Param("no"))
	if err != nil {
		return nil, err
	}
	received, err := h.Orders.Received(c.Request.Context(), o.ID)
	if err != nil {
		return nil, err
	}
	return gin.H{"status": o.Status, "received_amount": received}, nil
}

func (h *Handler) cancelOrder(c *gin.Context) (any, error) {
	return nil, h.Orders.CancelByNo(c.Request.Context(), session.Current(c).ID, c.Param("no"))
}
