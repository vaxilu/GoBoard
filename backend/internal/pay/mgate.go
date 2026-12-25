package pay

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"goboard/internal/httpx"
)

// MGate 没有公开的接口文档，字段与签名取自 Xboard 的 plugins-core/Mgate。
type MGate struct{}

func (MGate) Info() Info {
	return Info{
		Code: "mgate", Name: "MGate", Ack: "success",
		Fields: []Field{
			{Key: "url", Label: httpx.Term("接口网址"), Kind: FieldURL, Required: true},
			{Key: "app_id", Label: httpx.Term("应用 ID"), Kind: FieldText, Required: true},
			{Key: "app_secret", Label: httpx.Term("应用密钥"), Kind: FieldSecret, Required: true},
			{Key: currencyField, Label: httpx.Term("结算货币"), Kind: FieldCurrency, Required: true, Default: "CNY"},
		},
	}
}

// Validate 只接受有两位小数的货币：接口的金额是整数分，其他货币的最小单位含义没有说明。
func (MGate) Validate(cfg Config) error {
	if digits(cfg[currencyField]) != 2 {
		return httpx.Invalid("MGate 的结算货币必须有两位小数，如 CNY、USD")
	}
	return nil
}

// sign 对编码后的参数签名。PHP 的 http_build_query 会编码 ~，Go 不会。
func (MGate) sign(params url.Values, secret string) string {
	sum := md5.Sum([]byte(strings.ReplaceAll(params.Encode(), "~", "%7E") + secret))
	return hex.EncodeToString(sum[:])
}

func (g MGate) Create(ctx context.Context, c *Client, cfg Config, o Order) (*Checkout, error) {
	// 接口的金额以分为单位
	cents, ok := Restore(o.Amount, "1", 100)
	if !ok || cents <= 0 {
		return nil, fmt.Errorf("金额不正确：%s", o.Amount)
	}
	params := url.Values{
		"out_trade_no": {o.No}, "total_amount": {fmt.Sprint(cents)}, "notify_url": {o.NotifyURL}, "return_url": {o.ReturnURL},
		"source_currency": {o.Currency}, "app_id": {cfg["app_id"]},
	}
	params.Set("sign", g.sign(params, cfg["app_secret"]))
	b, err := c.form(ctx, cfg["url"]+"/v1/gateway/fetch", http.Header{"User-Agent": {"MGate"}}, params.Encode())
	if _, failed := errors.AsType[*StatusError](err); err != nil && !failed {
		return nil, err
	}
	var out struct {
		Message string `json:"message"`
		Data    struct {
			TradeNo text   `json:"trade_no"`
			PayURL  string `json:"pay_url"`
		} `json:"data"`
	}
	if json.Unmarshal(b, &out) != nil {
		return nil, errors.New("支付平台的响应无法识别")
	}
	if err != nil || out.Data.TradeNo == "" {
		return nil, fmt.Errorf("支付平台返回：%s", out.Message)
	}
	if len(out.Data.TradeNo) > 128 {
		return nil, errors.New("支付平台返回的单号过长")
	}
	return &Checkout{Kind: Redirect, Target: out.Data.PayURL, Reference: string(out.Data.TradeNo)}, checkoutURL(out.Data.PayURL)
}

func (g MGate) Notify(_ context.Context, _ *Client, cfg Config, n *Notification) (*Receipt, error) {
	params := n.Query
	if n.Method == http.MethodPost {
		var err error
		if params, err = url.ParseQuery(string(n.Body)); err != nil {
			return nil, errSignature
		}
	}
	values, ok := single(params)
	if !ok {
		return nil, errSignature
	}
	signed := url.Values{}
	for k, v := range values {
		if k != "sign" {
			signed.Set(k, v)
		}
	}
	if subtle.ConstantTimeCompare([]byte(g.sign(signed, cfg["app_secret"])), []byte(values["sign"])) != 1 {
		return nil, errSignature
	}
	if got, ok := values["app_id"]; ok && got != cfg["app_id"] {
		return nil, &Rejection{Reason: WrongMerchant, CheckoutNo: values["out_trade_no"], Expected: cfg["app_id"], Received: got}
	}
	// 只在付款后通知，没有状态字段。通知中不一定有金额，因此要求单号与发起支付时返回的一致
	out := &Receipt{
		CheckoutNo: values["out_trade_no"], TransactionNo: values["trade_no"], Reference: values["trade_no"], Currency: values["source_currency"],
	}
	if cents, ok := values["total_amount"]; ok {
		amount, valid := parseAmount(cents)
		if !valid || !amount.IsInt() {
			return nil, malformed("total_amount")
		}
		out.Amount = amount.Quo(amount, hundred).FloatString(2)
	}
	return out, nil
}
