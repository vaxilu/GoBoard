package pay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// CoinPaymentsV2 是新版平台的发票接口，见 https://docs.coinpayments.net/api。
type CoinPaymentsV2 struct{}

// coinPaymentsCurrencies 是法币在 CoinPayments 的编号，各实例相同，取自 GET /api/v2/currencies?types=fiat。
var coinPaymentsCurrencies = map[string]string{
	"USD": "5057", "EUR": "5195", "CAD": "4341", "GBP": "5043", "JPY": "4609", "AED": "5001", "AUD": "4253", "BRL": "5203",
	"CHF": "4973", "CNY": "4373", "HKD": "4561", "IDR": "4577", "INR": "4573", "KRW": "4627", "MXN": "4701", "MYR": "4675",
	"NZD": "4771", "PHP": "4825", "PLN": "5202", "RUB": "4860", "SGD": "4919", "THB": "4981", "TRY": "5166", "TWD": "5118",
	"UAH": "5197", "VND": "4921", "ZAR": "4927",
}

func (CoinPaymentsV2) Info() Info {
	return Info{
		Code: "coinpayments_v2", Name: "CoinPayments", Ack: "OK",
		Fields: []Field{
			{Key: "url", Label: httpx.Term("接口网址"), Kind: FieldURL, Required: true, Default: "https://a-api.coinpayments.net"},
			{Key: "client_id", Label: "Client ID", Kind: FieldText, Required: true},
			{Key: "client_secret", Label: "Client Secret", Kind: FieldSecret, Required: true},
			{Key: currencyField, Label: httpx.Term("结算货币"), Kind: FieldCurrency, Required: true, Default: "USD",
				Options: slices.Sorted(maps.Keys(coinPaymentsCurrencies))},
		},
	}
}

func (CoinPaymentsV2) Validate(Config) error { return nil }

const (
	coinPaymentsTime = "2006-01-02T15:04:05"
	// coinPaymentsMaxAge 是接受回调的时间差，超过则可能是截获后重放的请求
	coinPaymentsMaxAge = 5 * time.Minute
)

// sign 计算请求与回调共用的签名：以 BOM 开头，依次连接方法、地址、Client ID、时间和原始内容。
func (CoinPaymentsV2) sign(cfg Config, method, address, timestamp string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(cfg["client_secret"]))
	mac.Write([]byte("\ufeff" + method + address + cfg["client_id"] + timestamp))
	mac.Write(body)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func (g CoinPaymentsV2) call(ctx context.Context, c *Client, cfg Config, method, path string, in, out any) error {
	var body []byte
	if in != nil {
		var err error
		if body, err = json.Marshal(in); err != nil {
			return err
		}
	}
	address, timestamp := cfg["url"]+"/api/v2/merchant/invoices"+path, time.Now().UTC().Format(coinPaymentsTime)
	header := http.Header{}
	header.Set("X-CoinPayments-Client", cfg["client_id"])
	header.Set("X-CoinPayments-Timestamp", timestamp)
	header.Set("X-CoinPayments-Signature", g.sign(cfg, method, address, timestamp, body))
	return c.json(ctx, method, address, header, body, out)
}

func (g CoinPaymentsV2) Create(ctx context.Context, c *Client, cfg Config, o Order) (*Checkout, error) {
	in := map[string]any{
		"currency": coinPaymentsCurrencies[o.Currency], "invoiceId": o.No,
		"items":      []any{map[string]any{"name": o.No, "quantity": map[string]any{"value": 1}, "amount": o.Amount}},
		"amount":     map[string]any{"breakdown": map[string]string{"subtotal": o.Amount}, "total": o.Amount},
		"successUrl": o.ReturnURL, "cancelUrl": o.ReturnURL,
		"webhooks": []any{map[string]any{"notificationsUrl": o.NotifyURL, "notifications": []string{"invoiceCompleted"}}},
	}
	var out struct {
		Invoices []struct {
			ID           string `json:"id"`
			CheckoutLink string `json:"checkoutLink"`
		} `json:"invoices"`
	}
	if err := g.call(ctx, c, cfg, http.MethodPost, "", in, &out); err != nil {
		return nil, err
	}
	if len(out.Invoices) != 1 || !referencePattern.MatchString(out.Invoices[0].ID) {
		return nil, errors.New("支付平台没有返回发票编号")
	}
	invoice := out.Invoices[0]
	return &Checkout{Kind: Redirect, Target: invoice.CheckoutLink, Reference: invoice.ID}, checkoutURL(invoice.CheckoutLink)
}

func (g CoinPaymentsV2) Notify(ctx context.Context, c *Client, cfg Config, n *Notification) (*Receipt, error) {
	var event struct {
		Type    string `json:"type"`
		Invoice struct {
			ID string `json:"id"`
		} `json:"invoice"`
	}
	malformedBody := json.Unmarshal(n.Body, &event) != nil
	timestamp := n.Header.Get("X-CoinPayments-Timestamp")
	want := g.sign(cfg, n.Method, n.URL(event.Invoice.ID), timestamp, n.Body)
	if n.Header.Get("X-CoinPayments-Client") != cfg["client_id"] ||
		!hmac.Equal([]byte(want), []byte(n.Header.Get("X-CoinPayments-Signature"))) {
		return nil, errSignature
	}
	sent, err := time.Parse(coinPaymentsTime, timestamp)
	if err != nil || time.Since(sent).Abs() > coinPaymentsMaxAge {
		return nil, errSignature
	}
	if malformedBody {
		return nil, malformed("")
	}
	// paid 之后资金仍可能未到商户账户，官方要求以 completed 为准；大小写按官方建议忽略
	if !strings.EqualFold(event.Type, "invoiceCompleted") {
		return nil, nil
	}
	if !referencePattern.MatchString(event.Invoice.ID) {
		return nil, malformed("invoice.id")
	}
	return g.Query(ctx, c, cfg, "", event.Invoice.ID)
}

func (g CoinPaymentsV2) Query(ctx context.Context, c *Client, cfg Config, _, reference string) (*Receipt, error) {
	var out struct {
		ID        string `json:"id"`
		InvoiceID string `json:"invoiceId"`
		Status    string `json:"status"`
		Currency  struct {
			ID text `json:"id"`
		} `json:"currency"`
		Amount struct {
			Total text `json:"total"`
		} `json:"amount"`
	}
	if err := g.call(ctx, c, cfg, http.MethodGet, "/"+url.PathEscape(reference), nil, &out); err != nil {
		return nil, err
	}
	if out.ID != reference {
		return nil, errors.New("支付平台返回了其他发票")
	}
	if !strings.EqualFold(out.Status, "completed") {
		return nil, nil
	}
	// 不认识的编号原样返回，由调用方按币种不符处理
	currency := string(out.Currency.ID)
	for code, id := range coinPaymentsCurrencies {
		if id == currency {
			currency = code
			break
		}
	}
	return &Receipt{
		CheckoutNo: out.InvoiceID, TransactionNo: out.ID, Reference: out.ID, Amount: string(out.Amount.Total), Currency: currency,
	}, nil
}
