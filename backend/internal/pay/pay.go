// Package pay 实现各支付平台的下单、回调验签和查询，不涉及订单与数据库。
package pay

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// FieldKind 决定配置项的输入方式和校验规则。
type FieldKind string

const (
	FieldText FieldKind = "text"
	// FieldLong 是多行文字
	FieldLong FieldKind = "long"
	FieldURL  FieldKind = "url"
	// FieldSecret 不回显
	FieldSecret   FieldKind = "secret"
	FieldCurrency FieldKind = "currency"
)

// currencyField 是由管理员选择结算货币的平台使用的配置项。
const currencyField = "currency"

// Field 是一个配置项。
type Field struct {
	Key      string
	Label    httpx.Term
	Kind     FieldKind
	Required bool
	// Default 是新建时填入的值
	Default string
	// Options 不为空时只能从中选择
	Options []string
}

// Config 是一个支付方式的配置，键为 Field.Key。
type Config map[string]string

// Info 描述一个支付平台。
type Info struct {
	Code string
	Name httpx.Term
	// Currency 是固定的结算货币，为空时取配置中的 currency
	Currency string
	Fields   []Field
	// Ack 是成功处理回调后应答的内容
	Ack string
}

// Order 是向支付平台发起的一笔收款。
type Order struct {
	// No 是商户订单号，每次发起支付都不同
	No string
	// Amount 是以 Currency 计的金额，由 Convert 得出
	Amount   string
	Currency string
	SiteName string
	// NotifyURL 接收回调，ReturnURL 是付款后返回的页面
	NotifyURL, ReturnURL string
	// Deadline 是订单自动取消的时间
	Deadline time.Time
}

type CheckoutKind string

const (
	Redirect CheckoutKind = "redirect"
	QRCode   CheckoutKind = "qrcode"
)

// Checkout 是用户的付款入口。
type Checkout struct {
	Kind CheckoutKind
	// Target 是跳转地址或二维码内容
	Target string
	// Reference 是支付平台的单号，平台不返回时为空
	Reference string
	// ExpiresAt 是付款入口失效的时间，nil 表示未知
	ExpiresAt *time.Time
}

// Notification 是收到的一次回调。
type Notification struct {
	Method string
	// URL 返回发起支付时交给平台的回调地址，不是请求中的地址。reference 是平台的单号，可以来自尚未验证的内容
	URL    func(reference string) string
	Header http.Header
	Query  url.Values
	Body   []byte
}

// Receipt 是支付平台确认已完成的一笔收款。
type Receipt struct {
	// CheckoutNo 是发起支付时的商户订单号
	CheckoutNo    string
	TransactionNo string
	// Reference 不为空时必须与发起支付时的单号一致
	Reference string
	// Amount、Currency 为空表示平台没有提供，此时必须有 Reference，按发起支付时的金额和币种处理
	Amount   string
	Currency string
}

// Gateway 是一个支付平台。cfg 都已通过 Normalize。
type Gateway interface {
	Info() Info
	// Validate 检查 Normalize 之外的要求
	Validate(cfg Config) error
	Create(ctx context.Context, c *Client, cfg Config, o Order) (*Checkout, error)
	// Notify 验证回调并返回其中的收款，尚未付款时返回 nil。拒绝回调时返回 *Rejection
	Notify(ctx context.Context, c *Client, cfg Config, n *Notification) (*Receipt, error)
}

// Querier 由支持主动查询的支付平台实现。
type Querier interface {
	// Query 查询一次支付，尚未付款时返回 nil。checkoutNo 是商户订单号，reference 是发起支付时平台返回的单号
	Query(ctx context.Context, c *Client, cfg Config, checkoutNo, reference string) (*Receipt, error)
}

// gateways 是支持的支付平台，按此顺序显示。
var gateways = []Gateway{EPay{}, Alipay{}, BTCPay{}, CoinPayments{}, CoinPaymentsV2{}, MGate{}}

// Gateways 返回支持的支付平台。
func Gateways() []Gateway { return gateways }

// Find 按代码查找支付平台，不存在时返回 nil。
func Find(code string) Gateway {
	i := slices.IndexFunc(gateways, func(g Gateway) bool { return g.Info().Code == code })
	if i < 0 {
		return nil
	}
	return gateways[i]
}

// CurrencyOf 返回收款使用的货币。
func (i Info) CurrencyOf(cfg Config) string {
	if i.Currency != "" {
		return i.Currency
	}
	return cfg[currencyField]
}

// Normalize 整理并校验配置，结果只包含该平台的配置项。
func (i Info) Normalize(cfg Config) (Config, error) {
	out := make(Config, len(i.Fields))
	for _, f := range i.Fields {
		v := strings.TrimSpace(cfg[f.Key])
		if v == "" && f.Required {
			return nil, httpx.Invalidf("请填写%s", f.Label)
		}
		if err := f.normalize(&v); err != nil {
			return nil, err
		}
		out[f.Key] = v
	}
	for key := range cfg {
		if _, ok := out[key]; !ok {
			return nil, httpx.ErrBadRequest
		}
	}
	return out, nil
}

func (f Field) normalize(v *string) error {
	if len(*v) > 8<<10 {
		return httpx.Invalidf("%s过长", f.Label)
	}
	if *v == "" {
		return nil
	}
	if len(f.Options) > 0 && !slices.Contains(f.Options, *v) {
		return httpx.Invalidf("%s不正确", f.Label)
	}
	switch f.Kind {
	case FieldText, FieldSecret, FieldLong:
		return nil
	case FieldURL:
		*v = strings.TrimRight(*v, "/")
		u, err := url.Parse(*v)
		// 地址会附带密钥请求，只有本机调试可以不加密
		if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "localhost") {
			return httpx.Invalidf("%s应为 https 网址，且不能带参数", f.Label)
		}
		return nil
	case FieldCurrency:
		*v = strings.ToUpper(*v)
		if !currencyPattern.MatchString(*v) {
			return httpx.Invalidf("%s应为货币代码，如 USD", f.Label)
		}
		return nil
	default:
		panic("未知配置项类型：" + string(f.Kind))
	}
}

// Complete 检查必填项都有值。密钥为空时任何人都能算出签名，处理回调前必须检查。
func (i Info) Complete(cfg Config) bool {
	return !slices.ContainsFunc(i.Fields, func(f Field) bool { return f.Required && cfg[f.Key] == "" })
}

// Redact 从要保存或记录的文字中去掉密钥，包括网址编码后的写法。
func (i Info) Redact(cfg Config, s string) string {
	for _, f := range i.Fields {
		if v := cfg[f.Key]; f.Kind == FieldSecret && len(v) >= 4 {
			s = strings.NewReplacer(v, "***", url.QueryEscape(v), "***").Replace(s)
		}
	}
	return s
}

// RejectReason 说明回调未被接受的原因。
type RejectReason string

const (
	// BadSignature 包括签名错误、缺少签名和已过期的签名
	BadSignature RejectReason = "signature"
	// WrongMerchant 表示签名正确，但不属于配置中的商户
	WrongMerchant RejectReason = "merchant"
	// Malformed 表示签名正确，但内容缺失或无法识别
	Malformed RejectReason = "malformed"
	// Uncredited 表示平台收到了款项，但无法确定可以入账的金额
	Uncredited RejectReason = "uncredited"
)

// Rejection 表示回调未被接受。
type Rejection struct {
	Reason RejectReason
	// 其余字段只在签名正确时填写
	CheckoutNo, Expected, Received string
	// TransactionNo 是平台的单号，没有时为空
	TransactionNo string
}

func (r *Rejection) Error() string {
	return fmt.Sprintf("回调未被接受：%s，期望 %q，收到 %q", r.Reason, r.Expected, r.Received)
}

var errSignature = &Rejection{Reason: BadSignature}

func malformed(what string) *Rejection { return &Rejection{Reason: Malformed, Received: what} }

// checkoutURL 检查支付平台返回的付款地址，防止把用户带到脚本等地址。
func checkoutURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http" {
		return errors.New("支付平台没有返回可用的付款地址")
	}
	return nil
}

// single 返回每个参数的值。参数重复时各语言取值不同，会绕过签名，因此拒绝。
func single(values url.Values) (map[string]string, bool) {
	out := make(map[string]string, len(values))
	for k, v := range values {
		if len(v) != 1 {
			return nil, false
		}
		out[k] = v[0]
	}
	return out, true
}

// signContent 按键名排序后，把 keep 选中的参数以未编码的 k=v 用 & 连接。
func signContent(params map[string]string, keep func(k, v string) bool) string {
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(params)) {
		if keep(k, params[k]) {
			parts = append(parts, k+"="+params[k])
		}
	}
	return strings.Join(parts, "&")
}
