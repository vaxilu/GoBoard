package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/pay"
	"goboard/internal/service"
)

type payment struct {
	ID           int64      `json:"id"`
	Gateway      string     `json:"gateway"`
	Name         string     `json:"name"`
	IconURL      string     `json:"icon_url"`
	Config       pay.Config `json:"config"`
	NotifyOrigin string     `json:"notify_origin"`
	// NotifyURL 是需要在支付平台填写或放行的回调地址
	NotifyURL string `json:"notify_url"`
	FeeFixed  int64  `json:"fee_fixed"`
	// FeeRate 的单位为 0.01%
	FeeRate int32 `json:"fee_rate"`
	// ExchangeRate 是 1 单位站点货币折合的 Currency，不需要换算时为空
	ExchangeRate string    `json:"exchange_rate"`
	Currency     string    `json:"currency"`
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
}

func (h *Handler) listPayments(c *gin.Context) (any, error) {
	methods, err := h.Payments.List(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]payment, len(methods))
	for i, m := range methods {
		out[i] = payment{
			ID: m.ID, Gateway: m.Payment.Gateway, Name: m.Name, IconURL: m.IconUrl, Config: m.MaskedConfig(), NotifyOrigin: m.NotifyOrigin,
			NotifyURL: h.Payments.NotifyURL(m), FeeFixed: m.FeeFixed, FeeRate: m.FeeRate, ExchangeRate: m.ExchangeRate,
			Currency: m.Currency(), Enabled: m.Enabled, CreatedAt: m.CreatedAt,
		}
	}
	return out, nil
}

type gateway struct {
	Code string `json:"code"`
	Name string `json:"name"`
	// Currency 是固定的结算货币，为空时由配置项 currency 决定
	Currency string `json:"currency"`
	// Queryable 表示可以主动查询付款情况
	Queryable bool           `json:"queryable"`
	Fields    []gatewayField `json:"fields"`
}

type gatewayField struct {
	Key      string        `json:"key"`
	Label    string        `json:"label"`
	Kind     pay.FieldKind `json:"kind"`
	Required bool          `json:"required"`
	Default  string        `json:"default"`
	Options  []string      `json:"options"`
}

func (h *Handler) listGateways(c *gin.Context) (any, error) {
	translate, gateways := httpx.Translator(c), pay.Gateways()
	out := make([]gateway, len(gateways))
	for i, g := range gateways {
		info := g.Info()
		_, queryable := g.(pay.Querier)
		out[i] = gateway{info.Code, translate(info.Name), info.Currency, queryable, make([]gatewayField, len(info.Fields))}
		for j, f := range info.Fields {
			options := f.Options
			if options == nil {
				options = []string{}
			}
			out[i].Fields[j] = gatewayField{f.Key, translate(f.Label), f.Kind, f.Required, f.Default, options}
		}
	}
	return out, nil
}

func (h *Handler) createPayment(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.PaymentInput](c)
	if err != nil {
		return nil, err
	}
	id, err := h.Payments.Create(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"id": id}, nil
}

func (h *Handler) updatePayment(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[service.PaymentInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Payments.Update(c.Request.Context(), session.ActorOf(c), id, in)
}

func (h *Handler) setPaymentEnabled(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	in, err := httpx.Bind[struct {
		Enabled bool `json:"enabled"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Payments.SetEnabled(c.Request.Context(), id, in.Enabled)
}

func (h *Handler) deletePayment(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Payments.Delete(c.Request.Context(), id)
}

func (h *Handler) sortPayments(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Payments.Sort(c.Request.Context(), in.IDs)
}

type paymentIssue struct {
	ID          int64  `json:"id"`
	PaymentName string `json:"payment_name"`
	Kind        string `json:"kind"`
	// OrderNo 为空表示来源不可信；OrderID 为 null 表示没有对应的订单
	OrderNo       string `json:"order_no"`
	OrderID       *int64 `json:"order_id"`
	TransactionNo string `json:"transaction_no"`
	// Credited 是这笔流水已入账的金额（分），没有入账时为 null
	Credited    *int64    `json:"credited_amount"`
	Expected    string    `json:"expected"`
	Received    string    `json:"received"`
	IP          string    `json:"ip"`
	Occurrences int64     `json:"occurrences"`
	CreatedAt   time.Time `json:"created_at"`
	LastAt      time.Time `json:"last_at"`
}

func (h *Handler) listPaymentIssues(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Payments.Issues(c.Request.Context(), page)
	if err != nil {
		return nil, err
	}
	items := make([]paymentIssue, len(rows))
	for i, r := range rows {
		p := r.PaymentIssue
		items[i] = paymentIssue{p.ID, r.PaymentName, p.Kind, p.OrderNo, r.OrderID, p.TransactionNo, r.Credited, p.Expected, p.Received, p.Ip, p.Occurrences, p.CreatedAt, p.LastAt}
	}
	return httpx.List[paymentIssue]{Items: items, Total: total}, nil
}

func (h *Handler) syncOrderPayment(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	// 查询可能超过服务器默认的写入时限
	httpx.AllowSlow(c, 2*time.Minute)
	return h.Payments.Sync(c.Request.Context(), session.Current(c).ID, id)
}
