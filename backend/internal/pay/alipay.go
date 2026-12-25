package pay

import (
	"cmp"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"goboard/internal/httpx"
)

const alipayURL = "https://openapi.alipay.com/gateway.do"

// Alipay 是支付宝当面付（扫码支付），使用公钥模式的 RSA2 签名。
type Alipay struct{}

func (Alipay) Info() Info {
	return Info{
		Code: "alipay_f2f", Name: httpx.Term("支付宝当面付"), Currency: "CNY", Ack: "success",
		Fields: []Field{
			{Key: "app_id", Label: httpx.Term("应用 ID"), Kind: FieldText, Required: true},
			{Key: "private_key", Label: httpx.Term("应用私钥"), Kind: FieldSecret, Required: true},
			{Key: "public_key", Label: httpx.Term("支付宝公钥"), Kind: FieldLong, Required: true},
			{Key: "product_name", Label: httpx.Term("商品名称"), Kind: FieldText},
		},
	}
}

func (g Alipay) Validate(cfg Config) error {
	private, err := g.privateKey(cfg)
	if err != nil {
		return httpx.Invalid("应用私钥格式不正确")
	}
	public, err := g.publicKey(cfg)
	if err != nil {
		return httpx.Invalid("支付宝公钥格式不正确")
	}
	if private.PublicKey.Equal(public) {
		return httpx.Invalid("填写的是应用公钥，请从支付宝开放平台复制支付宝公钥")
	}
	return nil
}

var pemNoise = regexp.MustCompile(`-----[^-]+-----|\s+`)

// decodeKey 接受带或不带 PEM 头、单行或多行的密钥。
func (Alipay) decodeKey(s string) ([]byte, error) {
	return base64.StdEncoding.DecodeString(pemNoise.ReplaceAllString(s, ""))
}

func (g Alipay) privateKey(cfg Config) (*rsa.PrivateKey, error) {
	der, err := g.decodeKey(cfg["private_key"])
	if err != nil {
		return nil, errors.New("应用私钥格式不正确")
	}
	if key, err := x509.ParsePKCS1PrivateKey(der); err == nil {
		return key, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(der)
	if key, ok := parsed.(*rsa.PrivateKey); err == nil && ok {
		return key, nil
	}
	return nil, errors.New("应用私钥格式不正确")
}

func (g Alipay) publicKey(cfg Config) (*rsa.PublicKey, error) {
	der, err := g.decodeKey(cfg["public_key"])
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("支付宝公钥不是 RSA 公钥")
	}
	return key, nil
}

func (g Alipay) verify(cfg Config, content []byte, sign string) error {
	key, err := g.publicKey(cfg)
	if err != nil {
		return err
	}
	signature, err := base64.StdEncoding.DecodeString(sign)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(content)
	return rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], signature)
}

var beijing = time.FixedZone("UTC+8", 8*60*60)

type alipayResult struct {
	Code    string `json:"code"`
	Msg     string `json:"msg"`
	SubCode string `json:"sub_code"`
	SubMsg  string `json:"sub_msg"`

	QRCode      string `json:"qr_code"`
	OutTradeNo  string `json:"out_trade_no"`
	TradeNo     string `json:"trade_no"`
	TradeStatus string `json:"trade_status"`
	TotalAmount string `json:"total_amount"`
}

// call 调用接口并验证响应的签名。公共参数放在网址中，业务参数放在请求体中，与官方 SDK 相同。
func (g Alipay) call(ctx context.Context, c *Client, cfg Config, method, notifyURL string, content any) (*alipayResult, error) {
	biz, err := json.Marshal(content)
	if err != nil {
		return nil, err
	}
	params := map[string]string{
		"app_id": cfg["app_id"], "method": method, "format": "JSON", "charset": "utf-8", "sign_type": "RSA2", "version": "1.0",
		"timestamp": time.Now().In(beijing).Format(time.DateTime), "biz_content": string(biz),
	}
	if notifyURL != "" {
		params["notify_url"] = notifyURL
	}
	key, err := g.privateKey(cfg)
	if err != nil {
		return nil, err
	}
	// 请求的签名包含 sign_type，回调的签名不包含
	sum := sha256.Sum256([]byte(signContent(params, func(string, string) bool { return true })))
	signature, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, sum[:])
	if err != nil {
		return nil, err
	}
	query := url.Values{"sign": {base64.StdEncoding.EncodeToString(signature)}}
	for k, v := range params {
		if k != "biz_content" {
			query.Set(k, v)
		}
	}
	b, err := c.form(ctx, alipayURL+"?"+query.Encode(), http.Header{}, url.Values{"biz_content": {string(biz)}}.Encode())
	if err != nil {
		return nil, err
	}
	return g.decode(cfg, b, strings.ReplaceAll(method, ".", "_")+"_response")
}

// decode 验证响应的签名，签名对象是响应中 name 对应内容的原文。
func (g Alipay) decode(cfg Config, b []byte, name string) (*alipayResult, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		return nil, errors.New("支付宝的响应无法识别")
	}
	var (
		out  alipayResult
		sign string
	)
	raw, ok := fields[name]
	if !ok {
		raw = fields["error_response"]
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, errors.New("支付宝的响应无法识别")
	}
	if out.Code != "10000" {
		return &out, nil
	}
	if json.Unmarshal(fields["sign"], &sign) != nil || g.verify(cfg, raw, sign) != nil {
		return nil, errors.New("支付宝的响应签名不正确，请检查支付宝公钥")
	}
	return &out, nil
}

func (r *alipayResult) err() error {
	return fmt.Errorf("支付宝返回 %s %s：%s", r.Code, cmp.Or(r.SubCode, r.Msg), r.SubMsg)
}

func (g Alipay) Create(ctx context.Context, c *Client, cfg Config, o Order) (*Checkout, error) {
	out, err := g.call(ctx, c, cfg, "alipay.trade.precreate", o.NotifyURL, map[string]string{
		"out_trade_no": o.No, "total_amount": o.Amount, "subject": cmp.Or(cfg["product_name"], o.SiteName),
		"time_expire": o.Deadline.In(beijing).Format(time.DateTime),
	})
	if err != nil {
		return nil, err
	}
	if out.Code != "10000" || out.QRCode == "" {
		return nil, out.err()
	}
	return &Checkout{Kind: QRCode, Target: out.QRCode}, nil
}

func (g Alipay) Notify(_ context.Context, _ *Client, cfg Config, n *Notification) (*Receipt, error) {
	values, err := url.ParseQuery(string(n.Body))
	if err != nil {
		return nil, errSignature
	}
	params, ok := single(values)
	if !ok || params["sign_type"] != "RSA2" {
		return nil, errSignature
	}
	content := signContent(params, func(k, _ string) bool { return k != "sign" && k != "sign_type" })
	if g.verify(cfg, []byte(content), params["sign"]) != nil {
		return nil, errSignature
	}
	if params["app_id"] != cfg["app_id"] {
		return nil, &Rejection{Reason: WrongMerchant, CheckoutNo: params["out_trade_no"], Expected: cfg["app_id"], Received: params["app_id"]}
	}
	return g.receipt(params["trade_status"], params["out_trade_no"], params["trade_no"], params["total_amount"]), nil
}

// receipt 只认已付款的状态。退款也会发送 TRADE_SUCCESS，流水号不变，不会重复入账。
func (Alipay) receipt(status, checkoutNo, tradeNo, amount string) *Receipt {
	if status != "TRADE_SUCCESS" && status != "TRADE_FINISHED" {
		return nil
	}
	return &Receipt{CheckoutNo: checkoutNo, TransactionNo: tradeNo, Amount: amount, Currency: "CNY"}
}

func (g Alipay) Query(ctx context.Context, c *Client, cfg Config, checkoutNo, _ string) (*Receipt, error) {
	out, err := g.call(ctx, c, cfg, "alipay.trade.query", "", map[string]string{"out_trade_no": checkoutNo})
	if err != nil {
		return nil, err
	}
	// 用户扫码之前，支付宝没有这笔交易
	if out.SubCode == "ACQ.TRADE_NOT_EXIST" {
		return nil, nil
	}
	if out.Code != "10000" {
		return nil, out.err()
	}
	if out.OutTradeNo != checkoutNo {
		return nil, errors.New("支付宝返回了其他订单")
	}
	return g.receipt(out.TradeStatus, out.OutTradeNo, out.TradeNo, out.TotalAmount), nil
}
