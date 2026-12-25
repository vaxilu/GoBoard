package user

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/pay"
	"goboard/internal/service"
)

type paymentOffer struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	IconURL string `json:"icon_url"`
	// Payable 是含手续费的应付金额
	HandlingAmount int64 `json:"handling_amount"`
	Payable        int64 `json:"payable"`
	// Charge 是折算成 Currency 后的金额，结算货币与站点货币相同时都为空
	Charge   string `json:"charge"`
	Currency string `json:"currency"`
}

func (h *Handler) listOrderPayments(c *gin.Context) (any, error) {
	offers, err := h.Payments.Offers(c.Request.Context(), session.Current(c).ID, c.Param("no"))
	if err != nil {
		return nil, err
	}
	out := make([]paymentOffer, len(offers))
	for i, o := range offers {
		out[i] = paymentOffer{ID: o.ID, Name: o.Name, IconURL: o.IconUrl, HandlingAmount: o.Handling, Payable: o.Payable}
		if o.Converted {
			out[i].Charge, out[i].Currency = o.Charge, o.Currency()
		}
	}
	return out, nil
}

type checkout struct {
	Kind pay.CheckoutKind `json:"kind"`
	// Target 是跳转地址或二维码内容
	Target    string     `json:"target"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func (h *Handler) payOrder(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.CheckoutRequest](c)
	if err != nil {
		return nil, err
	}
	out, err := h.Payments.Checkout(c.Request.Context(), session.Current(c).ID, c.Param("no"), in)
	if err != nil {
		return nil, err
	}
	return checkout{out.Kind, out.Target, out.ExpiresAt}, nil
}

// maxNotifyBytes 是回调请求体的上限。
const maxNotifyBytes = 256 << 10

// notifyPayment 接收支付平台的回调。应答为纯文本，内容由支付平台规定；失败时返回错误状态，由支付平台重试。
func (h *Handler) notifyPayment(c *gin.Context) {
	ctx := c.Request.Context()
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxNotifyBytes))
	if err != nil {
		c.String(http.StatusBadRequest, "fail")
		return
	}
	ack, err := h.Payments.Notify(ctx, c.Param("token"), &pay.Notification{
		Method: c.Request.Method, Header: c.Request.Header, Query: c.Request.URL.Query(), Body: body,
	}, c.ClientIP())
	if err != nil {
		status := http.StatusInternalServerError
		if e, ok := errors.AsType[*httpx.Error](err); ok {
			status = e.Status
		} else {
			slog.ErrorContext(ctx, "处理支付回调失败", "err", err)
		}
		c.String(status, "fail")
		return
	}
	c.String(http.StatusOK, ack)
}
