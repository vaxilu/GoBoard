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
	"regexp"
	"strings"

	"goboard/internal/httpx"
)

// EPay 是易支付的 MD5 接口，协议见 https://github.com/maajiko/Epay 的 template/default/doc.inc.php。
type EPay struct{}

func (EPay) Info() Info {
	return Info{
		Code: "epay", Name: httpx.Term("易支付"), Currency: "CNY", Ack: "success",
		Fields: []Field{
			{Key: "url", Label: httpx.Term("接口网址"), Kind: FieldURL, Required: true},
			{Key: "pid", Label: httpx.Term("商户 ID"), Kind: FieldText, Required: true},
			{Key: "key", Label: httpx.Term("商户密钥"), Kind: FieldSecret, Required: true},
			{Key: "type", Label: httpx.Term("支付渠道代码"), Kind: FieldText},
		},
	}
}

var epayTypePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{0,32}$`)

func (EPay) Validate(cfg Config) error {
	if !epayTypePattern.MatchString(cfg["type"]) {
		return httpx.Invalid("支付渠道代码只能包含字母、数字、下划线和连字符")
	}
	return nil
}

func (EPay) sign(params map[string]string, key string) string {
	content := signContent(params, func(k, v string) bool { return k != "sign" && k != "sign_type" && v != "" })
	sum := md5.Sum([]byte(content + key))
	return hex.EncodeToString(sum[:])
}

// Create 不请求支付平台，由用户的浏览器打开带签名的地址。
func (g EPay) Create(_ context.Context, _ *Client, cfg Config, o Order) (*Checkout, error) {
	params := map[string]string{
		"pid": cfg["pid"], "type": cfg["type"], "out_trade_no": o.No, "notify_url": o.NotifyURL, "return_url": o.ReturnURL,
		"name": o.No, "money": o.Amount,
	}
	query := url.Values{"sign": {g.sign(params, cfg["key"])}, "sign_type": {"MD5"}}
	for k, v := range params {
		if v != "" {
			query.Set(k, v)
		}
	}
	return &Checkout{Kind: Redirect, Target: cfg["url"] + "/submit.php?" + query.Encode()}, nil
}

func (g EPay) Notify(_ context.Context, _ *Client, cfg Config, n *Notification) (*Receipt, error) {
	values := n.Query
	if n.Method == http.MethodPost {
		var err error
		if values, err = url.ParseQuery(string(n.Body)); err != nil {
			return nil, errSignature
		}
	}
	params, ok := single(values)
	if !ok || params["sign_type"] != "" && !strings.EqualFold(params["sign_type"], "MD5") ||
		subtle.ConstantTimeCompare([]byte(g.sign(params, cfg["key"])), []byte(strings.ToLower(params["sign"]))) != 1 {
		return nil, errSignature
	}
	if params["pid"] != cfg["pid"] {
		return nil, &Rejection{Reason: WrongMerchant, CheckoutNo: params["out_trade_no"], Expected: cfg["pid"], Received: params["pid"]}
	}
	if params["trade_status"] != "TRADE_SUCCESS" {
		return nil, nil
	}
	return &Receipt{CheckoutNo: params["out_trade_no"], TransactionNo: params["trade_no"], Amount: params["money"], Currency: "CNY"}, nil
}

func (EPay) Query(ctx context.Context, c *Client, cfg Config, checkoutNo, _ string) (*Receipt, error) {
	query := url.Values{"act": {"order"}, "pid": {cfg["pid"]}, "key": {cfg["key"]}, "out_trade_no": {checkoutNo}}
	b, err := c.do(ctx, http.MethodGet, cfg["url"]+"/api.php?"+query.Encode(), nil, nil)
	if err != nil {
		return nil, err
	}
	var out struct {
		Code       text `json:"code"`
		Msg        text `json:"msg"`
		Status     text `json:"status"`
		PID        text `json:"pid"`
		TradeNo    text `json:"trade_no"`
		OutTradeNo text `json:"out_trade_no"`
		Money      text `json:"money"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, errors.New("支付平台的响应无法识别")
	}
	// 用户打开付款地址后平台才有这笔订单。没有订单与密钥错误等只能从 msg 区分
	if out.Code != "1" {
		if msg := string(out.Msg); strings.Contains(msg, "订单") && strings.Contains(msg, "不存在") {
			return nil, nil
		}
		return nil, fmt.Errorf("支付平台返回：%s", out.Msg)
	}
	if out.Status != "1" {
		return nil, nil
	}
	if string(out.PID) != cfg["pid"] || string(out.OutTradeNo) != checkoutNo {
		return nil, errors.New("支付平台返回了其他订单")
	}
	return &Receipt{CheckoutNo: checkoutNo, TransactionNo: string(out.TradeNo), Amount: string(out.Money), Currency: "CNY"}, nil
}
