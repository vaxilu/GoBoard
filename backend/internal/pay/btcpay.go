package pay

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// BTCPay 使用 BTCPay Server 的 Greenfield API，见 https://docs.btcpayserver.org/API/Greenfield/v1/。
type BTCPay struct{}

func (BTCPay) Info() Info {
	return Info{
		Code: "btcpay", Name: "BTCPay Server", Ack: "OK",
		Fields: []Field{
			{Key: "url", Label: httpx.Term("接口网址"), Kind: FieldURL, Required: true},
			{Key: "store_id", Label: httpx.Term("商店 ID"), Kind: FieldText, Required: true},
			{Key: "api_key", Label: httpx.Term("API 密钥"), Kind: FieldSecret, Required: true},
			{Key: "webhook_secret", Label: httpx.Term("Webhook 密钥"), Kind: FieldSecret, Required: true},
			{Key: currencyField, Label: httpx.Term("结算货币"), Kind: FieldCurrency, Required: true},
		},
	}
}

// referencePattern 是支付平台单号的格式，单号会拼进请求地址。
var referencePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func (BTCPay) Validate(cfg Config) error {
	if !referencePattern.MatchString(cfg["store_id"]) {
		return httpx.Invalid("商店 ID 不正确")
	}
	return nil
}

type btcpayInvoice struct {
	ID               string `json:"id"`
	StoreID          string `json:"storeId"`
	Amount           text   `json:"amount"`
	PaidAmount       text   `json:"paidAmount"`
	Currency         string `json:"currency"`
	CheckoutLink     string `json:"checkoutLink"`
	Status           string `json:"status"`
	AdditionalStatus string `json:"additionalStatus"`
	ExpirationTime   int64  `json:"expirationTime"`
	Metadata         struct {
		OrderID text `json:"orderId"`
	} `json:"metadata"`
}

// call 调用商店的发票接口，path 接在发票列表的地址之后。
func (BTCPay) call(ctx context.Context, c *Client, cfg Config, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	header := http.Header{"Authorization": {"token " + cfg["api_key"]}}
	return c.json(ctx, method, cfg["url"]+"/api/v1/stores/"+url.PathEscape(cfg["store_id"])+"/invoices"+path, header, body, out)
}

func (g BTCPay) Create(ctx context.Context, c *Client, cfg Config, o Order) (*Checkout, error) {
	var invoice btcpayInvoice
	err := g.call(ctx, c, cfg, http.MethodPost, "", map[string]any{
		"amount": o.Amount, "currency": o.Currency, "metadata": map[string]string{"orderId": o.No},
		"checkout": map[string]any{"redirectURL": o.ReturnURL, "redirectAutomatically": true},
	}, &invoice)
	if err != nil {
		return nil, err
	}
	if !referencePattern.MatchString(invoice.ID) {
		return nil, errors.New("支付平台没有返回发票编号")
	}
	if err := checkoutURL(invoice.CheckoutLink); err != nil {
		return nil, err
	}
	out := &Checkout{Kind: Redirect, Target: invoice.CheckoutLink, Reference: invoice.ID}
	if invoice.ExpirationTime > 0 {
		at := time.Unix(invoice.ExpirationTime, 0).UTC()
		out.ExpiresAt = &at
	}
	return out, nil
}

func (g BTCPay) Notify(ctx context.Context, c *Client, cfg Config, n *Notification) (*Receipt, error) {
	mac := hmac.New(sha256.New, []byte(cfg["webhook_secret"]))
	mac.Write(n.Body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(want), []byte(n.Header.Get("BTCPay-Sig"))) {
		return nil, errSignature
	}
	var event struct {
		Type      string `json:"type"`
		StoreID   string `json:"storeId"`
		InvoiceID string `json:"invoiceId"`
	}
	if json.Unmarshal(n.Body, &event) != nil {
		return nil, malformed("")
	}
	// 迟付和少付的发票不会结算，因此处理所有发票事件，由发票的状态决定
	if !strings.HasPrefix(event.Type, "Invoice") {
		return nil, nil
	}
	if event.StoreID != cfg["store_id"] {
		return nil, &Rejection{Reason: WrongMerchant, Expected: cfg["store_id"], Received: event.StoreID}
	}
	if !referencePattern.MatchString(event.InvoiceID) {
		return nil, malformed("invoiceId")
	}
	// 事件中没有金额，以查询到的发票为准
	return g.Query(ctx, c, cfg, "", event.InvoiceID)
}

func (g BTCPay) Query(ctx context.Context, c *Client, cfg Config, _, reference string) (*Receipt, error) {
	var invoice btcpayInvoice
	if err := g.call(ctx, c, cfg, http.MethodGet, "/"+url.PathEscape(reference), nil, &invoice); err != nil {
		return nil, err
	}
	if invoice.ID != reference || invoice.StoreID != cfg["store_id"] {
		return nil, errors.New("支付平台返回了其他发票")
	}
	out := &Receipt{
		CheckoutNo: string(invoice.Metadata.OrderID), TransactionNo: invoice.ID, Reference: invoice.ID,
		Amount: string(invoice.Amount), Currency: invoice.Currency,
	}
	switch invoice.Status {
	case "New", "Processing":
		return nil, nil
	case "Settled":
		// 多付时以实际收到的为准，其余情况包括商户手动确认
		if invoice.AdditionalStatus != "PaidOver" {
			return out, nil
		}
	case "Expired", "Invalid":
		// PaidPartial 少付，PaidLate 过期后付清，都不会再结算。Marked 是商户手动作废
		paid, ok := parseAmount(string(invoice.PaidAmount))
		if invoice.AdditionalStatus == "Marked" || ok && paid.Sign() == 0 || !ok && invoice.AdditionalStatus == "None" {
			return nil, nil
		}
	default:
		return nil, errors.New("支付平台返回了未知的发票状态")
	}
	confirmed, err := g.confirmed(ctx, c, cfg, reference)
	if err != nil {
		return nil, err
	}
	// 付款确认后会再次通知；作废的发票不再变化
	if !confirmed && invoice.Status == "Expired" {
		return nil, nil
	}
	// 较早的版本没有 paidAmount
	if _, ok := parseAmount(string(invoice.PaidAmount)); !ok || !confirmed {
		if invoice.Status == "Settled" {
			return out, nil
		}
		return nil, &Rejection{
			Reason: Uncredited, CheckoutNo: out.CheckoutNo, TransactionNo: invoice.ID, Expected: out.Amount + " " + out.Currency,
			Received: "invoice " + invoice.ID + ", " + invoice.AdditionalStatus + ", paidAmount " + cmp.Or(string(invoice.PaidAmount), "?"),
		}
	}
	out.Amount = string(invoice.PaidAmount)
	return out, nil
}

// confirmed 判断发票的付款是否都已确认，paidAmount 包括尚未确认的付款。
func (g BTCPay) confirmed(ctx context.Context, c *Client, cfg Config, reference string) (bool, error) {
	var methods []struct {
		Payments []struct {
			Status string `json:"status"`
		} `json:"payments"`
	}
	if err := g.call(ctx, c, cfg, http.MethodGet, "/"+url.PathEscape(reference)+"/payment-methods", nil, &methods); err != nil {
		return false, err
	}
	for _, m := range methods {
		for _, p := range m.Payments {
			if p.Status == "Processing" {
				return false, nil
			}
		}
	}
	return true, nil
}
