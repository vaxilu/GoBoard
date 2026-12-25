package node

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"goboard/internal/httpx"
)

type XHTTPSettings struct {
	Host  string      `json:"host,omitempty"`
	Path  string      `json:"path,omitempty"`
	Mode  string      `json:"mode,omitempty"`
	Extra *XHTTPExtra `json:"extra,omitempty"`
}

// XHTTPExtra 是 XHTTP 的附加参数，键名与 Xray 的 extra 一致，soga 忽略其中只用于客户端的部分。
type XHTTPExtra struct {
	Headers              map[string]string `json:"headers,omitempty"`
	XPaddingBytes        Range             `json:"xPaddingBytes,omitempty"`
	XPaddingObfsMode     bool              `json:"xPaddingObfsMode,omitempty"`
	XPaddingKey          string            `json:"xPaddingKey,omitempty"`
	XPaddingHeader       string            `json:"xPaddingHeader,omitempty"`
	XPaddingPlacement    string            `json:"xPaddingPlacement,omitempty"`
	XPaddingMethod       string            `json:"xPaddingMethod,omitempty"`
	UplinkHTTPMethod     string            `json:"uplinkHTTPMethod,omitempty"`
	SessionPlacement     string            `json:"sessionPlacement,omitempty"`
	SessionKey           string            `json:"sessionKey,omitempty"`
	SeqPlacement         string            `json:"seqPlacement,omitempty"`
	SeqKey               string            `json:"seqKey,omitempty"`
	UplinkDataPlacement  string            `json:"uplinkDataPlacement,omitempty"`
	UplinkDataKey        string            `json:"uplinkDataKey,omitempty"`
	UplinkChunkSize      Range             `json:"uplinkChunkSize,omitempty"`
	ScMaxEachPostBytes   Range             `json:"scMaxEachPostBytes,omitempty"`
	ScMaxBufferedPosts   int64             `json:"scMaxBufferedPosts,omitempty"`
	ScStreamUpServerSecs Range             `json:"scStreamUpServerSecs,omitempty"`
	NoSSEHeader          bool              `json:"noSSEHeader,omitempty"`
	ServerMaxHeaderBytes int32             `json:"serverMaxHeaderBytes,omitempty"`

	// 以下只用于客户端
	NoGRPCHeader         bool       `json:"noGRPCHeader,omitempty"`
	ScMinPostsIntervalMs Range      `json:"scMinPostsIntervalMs,omitempty"`
	Xmux                 *XHTTPXmux `json:"xmux,omitempty"`
}

// XHTTPXmux 是客户端的连接复用参数。
type XHTTPXmux struct {
	MaxConcurrency   Range `json:"maxConcurrency,omitempty"`
	MaxConnections   Range `json:"maxConnections,omitempty"`
	CMaxReuseTimes   Range `json:"cMaxReuseTimes,omitempty"`
	HMaxRequestTimes Range `json:"hMaxRequestTimes,omitempty"`
	HMaxReusableSecs Range `json:"hMaxReusableSecs,omitempty"`
	HKeepAlivePeriod int32 `json:"hKeepAlivePeriod,omitempty"`
}

// UnmarshalJSON 拒绝不认识的键，它们大多是拼写错误，soga 不会报错但也不会生效。
func (x *XHTTPExtra) UnmarshalJSON(b []byte) error {
	type plain XHTTPExtra
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode((*plain)(x)); err != nil {
		return httpx.Invalid("XHTTP 附加参数的名称或取值不正确")
	}
	return nil
}

// Range 是数字或「a-b」形式的闭区间。
type Range string

func (r *Range) UnmarshalJSON(b []byte) error {
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v := v.(type) {
	case nil:
	case float64, string:
		*r = Range(strings.ReplaceAll(strings.Trim(string(b), `"`), " ", ""))
	case map[string]any:
		*r = Range(fmt.Sprintf("%.0f-%.0f", v["from"], v["to"]))
	default:
		return fmt.Errorf("区间类型不正确：%T", v)
	}
	if _, _, ok := r.bounds(); *r != "" && !ok {
		return fmt.Errorf("区间格式不正确：%s", *r)
	}
	return nil
}

func (r Range) bounds() (from, to int64, ok bool) {
	low, high, ranged := strings.Cut(string(r), "-")
	if !ranged {
		high = low
	}
	from, err := strconv.ParseInt(low, 10, 32)
	if err != nil {
		return 0, 0, false
	}
	to, err = strconv.ParseInt(high, 10, 32)
	return from, to, err == nil && from >= 0 && from <= to
}

var (
	xhttpKeyPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	metaPlacements   = []string{"", "path", "query", "header", "cookie"}
	paddingPlacement = []string{"", "queryInHeader", "header", "query", "cookie"}
	dataPlacements   = []string{"", "auto", "body", "header", "cookie"}
)

const xhttpModePacketUp = "packet-up"

func (x *XHTTPSettings) validate() error {
	if x == nil || !pathPattern.MatchString(x.Path) {
		return httpx.Invalid("XHTTP 路径需要以 / 开头")
	}
	if x.Host != "" && !hostnamePattern.MatchString(x.Host) {
		return httpx.Invalid("XHTTP Host 不是正确的域名")
	}
	if _, err := oneOf("XHTTP 模式", x.Mode, "auto", xhttpModePacketUp, "stream-up", "stream-one"); err != nil {
		return err
	}
	if x.Extra == nil {
		return nil
	}
	return x.Extra.validate(x.Mode)
}

// normalize 在会话与序号都不放在路径中时补上末尾的 /：客户端此时原样使用路径，而 soga 只接受以 / 结尾的。
func (x *XHTTPSettings) normalize() *XHTTPSettings {
	out := *x
	inPath := func(placement string) bool { return placement == "" || placement == "path" }
	if e := x.Extra; e != nil && !inPath(e.SessionPlacement) && !inPath(e.SeqPlacement) && !strings.HasSuffix(x.Path, "/") && !strings.Contains(x.Path, "?") {
		out.Path += "/"
	}
	return &out
}

func (x *XHTTPExtra) validate(mode string) error {
	if len(x.Headers) > 32 {
		return httpx.Invalid("XHTTP 附加参数最多包含 32 个请求头")
	}
	for name, value := range x.Headers {
		if !xhttpKeyPattern.MatchString(name) || strings.EqualFold(name, "host") || len(value) > 1024 || strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) {
			return httpx.Invalidf("XHTTP 附加参数中的请求头不正确：%s", name)
		}
	}
	for _, key := range []string{x.XPaddingKey, x.XPaddingHeader, x.SessionKey, x.SeqKey, x.UplinkDataKey} {
		if key != "" && !xhttpKeyPattern.MatchString(key) {
			return httpx.Invalidf("XHTTP 附加参数中的名称不正确：%s", key)
		}
	}
	for _, field := range []struct {
		name, value string
		allowed     []string
	}{
		{"xPaddingPlacement", x.XPaddingPlacement, paddingPlacement},
		{"xPaddingMethod", x.XPaddingMethod, []string{"", "repeat-x", "tokenish"}},
		{"uplinkHTTPMethod", x.UplinkHTTPMethod, []string{"", "POST", "PUT", "PATCH", "GET"}},
		{"sessionPlacement", x.SessionPlacement, metaPlacements},
		{"seqPlacement", x.SeqPlacement, metaPlacements},
		{"uplinkDataPlacement", x.UplinkDataPlacement, dataPlacements},
	} {
		if _, err := oneOf(httpx.Term(field.name), field.value, field.allowed...); err != nil {
			return err
		}
	}
	inBody := x.UplinkDataPlacement == "" || x.UplinkDataPlacement == "auto" || x.UplinkDataPlacement == "body"
	if mode != xhttpModePacketUp && (x.UplinkHTTPMethod == "GET" || !inBody) {
		return httpx.Invalid("XHTTP 附加参数中，GET 上行和在请求头、Cookie 中传数据只能用于 packet-up 模式")
	}
	// 客户端不接受上限为 0 的这几项
	for _, r := range []Range{x.XPaddingBytes, x.ScMaxEachPostBytes, x.ScMinPostsIntervalMs} {
		if from, _, _ := r.bounds(); r != "" && from == 0 {
			return httpx.Invalid("XHTTP 附加参数中，xPaddingBytes、scMaxEachPostBytes、scMinPostsIntervalMs 应大于 0")
		}
	}
	if x.ScMaxBufferedPosts < 0 || x.ScMaxBufferedPosts > 10_000 || x.ServerMaxHeaderBytes < 0 || x.ServerMaxHeaderBytes > 1<<20 {
		return httpx.Invalid("XHTTP 附加参数中，scMaxBufferedPosts 或 serverMaxHeaderBytes 超出范围")
	}
	return nil
}
