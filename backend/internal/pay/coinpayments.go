package pay

import (
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"net/url"
	"strconv"

	"goboard/internal/httpx"
)

// CoinPayments 是旧版平台（www.coinpayments.net）的简单按钮与 IPN，
// 协议见 https://web.archive.org/web/20211122210719/https://www.coinpayments.net/merchant-tools-ipn。
type CoinPayments struct{}

func (CoinPayments) Info() Info {
	return Info{
		Code: "coinpayments", Name: httpx.Term("CoinPayments（旧版）"), Ack: "IPN OK",
		Fields: []Field{
			{Key: "merchant_id", Label: httpx.Term("商户 ID"), Kind: FieldText, Required: true},
			{Key: "ipn_secret", Label: httpx.Term("IPN 密钥"), Kind: FieldSecret, Required: true},
			{Key: currencyField, Label: httpx.Term("结算货币"), Kind: FieldCurrency, Required: true, Default: "USD"},
		},
	}
}

func (CoinPayments) Validate(Config) error { return nil }

// Create 不请求支付平台。地址没有签名，用户可以改动金额和币种，处理回调时必须核对。
func (CoinPayments) Create(_ context.Context, _ *Client, cfg Config, o Order) (*Checkout, error) {
	query := url.Values{
		"cmd": {"_pay_simple"}, "reset": {"1"}, "merchant": {cfg["merchant_id"]}, "item_name": {o.No}, "item_number": {o.No},
		"want_shipping": {"0"}, "currency": {o.Currency}, "amountf": {o.Amount},
		"success_url": {o.ReturnURL}, "cancel_url": {o.ReturnURL}, "ipn_url": {o.NotifyURL},
	}
	return &Checkout{Kind: Redirect, Target: "https://www.coinpayments.net/index.php?" + query.Encode()}, nil
}

func (CoinPayments) Notify(_ context.Context, _ *Client, cfg Config, n *Notification) (*Receipt, error) {
	// 对原始请求体签名，不能重新排序或编码
	mac := hmac.New(sha512.New, []byte(cfg["ipn_secret"]))
	mac.Write(n.Body)
	if !hmac.Equal([]byte(hex.EncodeToString(mac.Sum(nil))), []byte(n.Header.Get("HMAC"))) {
		return nil, errSignature
	}
	values, err := url.ParseQuery(string(n.Body))
	if err != nil {
		return nil, malformed("")
	}
	if got := values.Get("merchant"); got != cfg["merchant_id"] {
		return nil, &Rejection{Reason: WrongMerchant, CheckoutNo: values.Get("item_number"), Expected: cfg["merchant_id"], Received: got}
	}
	// 充值和提现也会通知，字段含义不同
	if values.Get("ipn_type") != "simple" {
		return nil, nil
	}
	status, err := strconv.Atoi(values.Get("status"))
	if err != nil {
		return nil, malformed("status")
	}
	// 2 表示已收款、等待每日结算；其余小于 100 的状态尚未完成，小于 0 为失败或退款
	if status < 100 && status != 2 {
		return nil, nil
	}
	return &Receipt{
		CheckoutNo: values.Get("item_number"), TransactionNo: values.Get("txn_id"),
		Amount: values.Get("amount1"), Currency: values.Get("currency1"),
	}, nil
}
