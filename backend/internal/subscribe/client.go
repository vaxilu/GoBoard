package subscribe

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/node"
	"goboard/internal/store/db"
)

// Format 是订阅内容的格式，取值也用作 flag 参数。
type Format string

const (
	Links        Format = "links"
	ClashMeta    Format = "clashmeta"
	Clash        Format = "clash"
	Stash        Format = "stash"
	SingBox      Format = "singbox"
	Shadowrocket Format = "shadowrocket"
	QuantumultX  Format = "quantumultx"
	Loon         Format = "loon"
	Surge        Format = "surge"
	Surfboard    Format = "surfboard"
	SIP008       Format = "sip008"
)

func (f Format) contentType() string {
	switch f {
	case ClashMeta, Clash, Stash:
		return "text/yaml; charset=utf-8"
	case SingBox, SIP008:
		return "application/json; charset=utf-8"
	case Links, Shadowrocket, QuantumultX, Loon, Surge, Surfboard:
		return "text/plain; charset=utf-8"
	default:
		panic("未知订阅格式：" + string(f))
	}
}

// Extension 是下载文件的扩展名，只有按扩展名识别配置的客户端需要。
func (f Format) Extension() string {
	switch f {
	case Surge, Surfboard:
		return ".conf"
	case Links, ClashMeta, Clash, Stash, SingBox, Shadowrocket, QuantumultX, Loon, SIP008:
		return ""
	default:
		panic("未知订阅格式：" + string(f))
	}
}

// Client 是请求订阅的客户端。
type Client struct {
	Format Format
	app    *app
	// 版本未知时为 nil，此时不按版本过滤
	version version
}

type version []int

var versionPattern = regexp.MustCompile(`^[/ ]v?([0-9]{1,9}(?:\.[0-9]{1,9}){0,3})`)

func parseVersion(s string) version {
	var v version
	for part := range strings.SplitSeq(s, ".") {
		n, _ := strconv.Atoi(part)
		v = append(v, n)
	}
	// 去掉末尾的零，使 3.4 与 3.4.0 相等
	for len(v) > 1 && v[len(v)-1] == 0 {
		v = v[:len(v)-1]
	}
	return v
}

// before 在版本已知且低于 s 时为真。
func (v version) before(s string) bool {
	return v != nil && slices.Compare(v, parseVersion(s)) < 0
}

// feature 是只有新版客户端才支持的能力。
type feature int

const (
	featureHysteria feature = iota
	featureSalamander
	featureAnyTLS
	featureMieru
	featureReality
	featureVision
	featureSS2022
	featureEncryption
	featureXHTTP
	featureXHTTPExtra
)

func featuresOf(s *db.Server) []feature {
	var out []feature
	add := func(when bool, f feature) {
		if when {
			out = append(out, f)
		}
	}
	c := s.Config
	add(s.Protocol == node.Hysteria, featureHysteria)
	add(c.Obfs == node.ObfsSalamander, featureSalamander)
	add(s.Protocol == node.AnyTLS, featureAnyTLS)
	add(s.Protocol == node.Mieru, featureMieru)
	add(c.TLSType == node.TLSReality, featureReality)
	add(c.Flow != "", featureVision)
	add(c.Is2022(), featureSS2022)
	add(s.Client.Encryption != "", featureEncryption)
	add(c.StreamType == node.StreamXHTTP, featureXHTTP)
	add(c.XHTTPSettings != nil && c.XHTTPSettings.Extra != nil, featureXHTTPExtra)
	return out
}

// app 描述一种客户端。keyword 是 flag 或 User-Agent 中的标识，小写。
type app struct {
	keyword string
	format  Format
	// minimum 是各能力的最低版本，没有列出的不限制，never 表示各版本都不支持
	minimum map[feature]string
}

const never = ""

// 各客户端支持该功能的最低版本
var (
	mihomoCore = map[feature]string{
		featureMieru: "1.19.0", featureAnyTLS: "1.19.3", featureEncryption: "1.19.13",
		featureXHTTP: "1.19.22", featureXHTTPExtra: "1.19.24",
	}
	singBoxCore = map[feature]string{
		featureHysteria: "1.5.0", featureVision: "1.5.0", featureReality: "1.6.0", featureAnyTLS: "1.12.0",
	}
	stashApp = map[feature]string{
		featureHysteria: "2.5.0", featureSS2022: "3.0.0", featureVision: "3.1.0", featureAnyTLS: "3.3.0",
		featureSalamander: "3.4", featureReality: "3.6", featureEncryption: "3.6", featureXHTTP: "3.6", featureMieru: "3.6",
		featureXHTTPExtra: "5.0",
	}
	// 以下客户端内置 mihomo，版本号是客户端自己的
	vergeApp = map[feature]string{
		featureHysteria: "1.3.8", featureMieru: "2.0.3", featureAnyTLS: "2.2.2", featureEncryption: "2.4.1",
		featureXHTTP: "2.5.0", featureXHTTPExtra: "2.5.0",
	}
	flClashApp = map[feature]string{
		featureHysteria: "0.8.0", featureMieru: "0.8.74", featureAnyTLS: "0.8.77", featureEncryption: "0.8.88",
		featureXHTTP: "0.8.93", featureXHTTPExtra: "0.8.93",
	}
	androidApp = map[feature]string{
		featureHysteria: "2.9.0", featureMieru: "2.11.4", featureAnyTLS: "2.11.7", featureEncryption: "2.11.16",
		featureXHTTP: "2.11.25", featureXHTTPExtra: "2.11.27",
	}
	clashXApp = map[feature]string{
		featureHysteria: "1.3.5", featureMieru: "1.4.6", featureAnyTLS: "1.4.10", featureEncryption: "1.4.21",
		featureXHTTP: "1.4.32", featureXHTTPExtra: "1.4.34",
	}
	nyanpasuApp = map[feature]string{
		featureMieru: "2.0.0", featureAnyTLS: "2.0.0", featureEncryption: "2.0.0", featureXHTTP: "2.0.0", featureXHTTPExtra: "2.0.0",
	}
	// NekoBox 自行解析 Clash 格式，核心是 sing-box
	nekoBoxAndroid = map[feature]string{
		featureHysteria: "1.2.7", featureAnyTLS: "1.3.8", featureMieru: never, featureEncryption: never, featureXHTTP: never,
	}
	nekoBoxDesktop = map[feature]string{
		featureAnyTLS: never, featureMieru: never, featureEncryption: never, featureXHTTP: never,
	}
	surfboardApp = map[feature]string{
		featureSS2022: "2.26.0", featureHysteria: "2.26.0", featureAnyTLS: "2.27.0", featureSalamander: "2.32.2",
	}
)

// apps 按顺序匹配，标识互相包含或同时出现在一个 User-Agent 中的，更具体的排在前面：
// Hiddify 带有 clashmeta 和 sing-box，FlClash 带有 clash-verge，Stash 与各种 Clash Meta 客户端带有 clash。
var apps = []app{
	{"hiddify", Links, nil},
	{"surfboard", Surfboard, surfboardApp},
	{"surge ios", Surge, map[feature]string{featureHysteria: "2398"}},
	{"surge", Surge, nil},
	{"stash", Stash, stashApp},
	{"shadowrocket", Shadowrocket, map[feature]string{featureHysteria: "1993", featureAnyTLS: "2592"}},
	{"quantumult", QuantumultX, nil},
	{"loon", Loon, map[feature]string{featureHysteria: "637"}},
	{"nekobox/android", ClashMeta, nekoBoxAndroid},
	{"nekobox", ClashMeta, nekoBoxDesktop},
	{"flclash", ClashMeta, flClashApp},
	{"clashmetaforandroid", ClashMeta, androidApp},
	{"clash-verge", ClashMeta, vergeApp},
	{"verge", ClashMeta, vergeApp},
	{"nyanpasu", ClashMeta, nyanpasuApp},
	// 1.4.36 起版本号的位置是构建号，从 695 开始，按新版处理
	{"clashx meta", ClashMeta, clashXApp},
	{"mihomo", ClashMeta, mihomoCore},
	{"clash.meta", ClashMeta, mihomoCore},
	{"sing-box", SingBox, singBoxCore},
	{"singbox", SingBox, nil},
	{"meta", ClashMeta, nil},
	{"clash", Clash, nil},
	{"v2rayng", Links, map[feature]string{featureHysteria: "1.9.5"}},
	{"v2rayn", Links, map[feature]string{featureHysteria: "6.31"}},
	{"shadowsocks", SIP008, nil},
	{"sip008", SIP008, nil},
	{"links", Links, nil},
	{"general", Links, nil},
}

// Detect 识别客户端，known 表示能认出，认不出时使用通用链接。
// flag 决定格式。它通常不带版本，因此 User-Agent 属于同一格式时，由 User-Agent 决定客户端和版本。
func Detect(flag, userAgent string) (client Client, known bool) {
	client, known = parseClient(flag)
	agent, ok := parseClient(userAgent)
	if !known || ok && client.version == nil && agent.Format == client.Format {
		return agent, ok
	}
	return client, true
}

func parseClient(text string) (client Client, known bool) {
	text = strings.ToLower(strings.ReplaceAll(text, "%20", " "))
	for i := range apps {
		_, rest, found := strings.Cut(text, apps[i].keyword)
		if !found {
			continue
		}
		client = Client{Format: apps[i].format, app: &apps[i]}
		if m := versionPattern.FindStringSubmatch(rest); m != nil {
			client.version = parseVersion(m[1])
		}
		return client, true
	}
	return Client{Format: Links}, false
}

// transports 是一种格式中某个协议可用的传输方式与安全方式。
type transports struct {
	streams []string
	reality bool
}

var (
	allStreams   = []string{node.StreamTCP, node.StreamHTTP, node.StreamWS, node.StreamH2, node.StreamGRPC}
	withXHTTP    = append(slices.Clone(allStreams), node.StreamXHTTP)
	wsAndGRPC    = []string{node.StreamTCP, node.StreamWS, node.StreamGRPC}
	wsOnly       = []string{node.StreamTCP, node.StreamWS}
	httpAndWS    = []string{node.StreamTCP, node.StreamHTTP, node.StreamWS}
	loonStreams  = []string{node.StreamTCP, node.StreamHTTP, node.StreamWS, node.StreamGRPC}
	noStreams    = transports{}
	realityOnly  = transports{reality: true}
	capabilities = map[Format]map[node.Protocol]transports{
		Links: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.VLess: {withXHTTP, true},
			node.Trojan: {allStreams, true}, node.Hysteria: noStreams, node.AnyTLS: realityOnly, node.Socks: noStreams,
		},
		ClashMeta: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.VLess: {withXHTTP, true},
			node.Trojan: {wsAndGRPC, true}, node.Hysteria: noStreams, node.AnyTLS: noStreams, node.Mieru: noStreams, node.Socks: noStreams,
		},
		Clash: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.Trojan: {streams: wsAndGRPC}, node.Socks: noStreams,
		},
		Stash: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.VLess: {withXHTTP, true},
			node.Trojan: {wsAndGRPC, true}, node.Hysteria: noStreams, node.AnyTLS: noStreams, node.Mieru: noStreams, node.Socks: noStreams,
		},
		SingBox: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.VLess: {allStreams, true},
			node.Trojan: {allStreams, true}, node.Hysteria: noStreams, node.AnyTLS: realityOnly, node.Socks: noStreams,
		},
		Shadowrocket: {
			node.Shadowsocks: noStreams, node.VMess: {streams: allStreams}, node.VLess: {withXHTTP, true},
			node.Trojan:   {[]string{node.StreamTCP, node.StreamWS, node.StreamH2, node.StreamGRPC}, true},
			node.Hysteria: noStreams, node.AnyTLS: noStreams, node.Socks: noStreams,
		},
		QuantumultX: {
			node.Shadowsocks: noStreams, node.VMess: {streams: httpAndWS}, node.VLess: {httpAndWS, true},
			node.Trojan: {wsOnly, true}, node.AnyTLS: realityOnly, node.Socks: noStreams,
		},
		Loon: {
			node.Shadowsocks: noStreams, node.VMess: {streams: loonStreams}, node.VLess: {loonStreams, true},
			node.Trojan: {wsAndGRPC, true}, node.Hysteria: noStreams, node.AnyTLS: realityOnly, node.Socks: noStreams,
		},
		Surge: {
			node.Shadowsocks: noStreams, node.VMess: {streams: wsOnly}, node.Trojan: {streams: wsOnly},
			node.Hysteria: noStreams, node.AnyTLS: noStreams, node.Socks: noStreams,
		},
		Surfboard: {
			node.Shadowsocks: noStreams, node.VMess: {streams: wsOnly}, node.Trojan: {streams: wsOnly},
			node.Hysteria: noStreams, node.AnyTLS: noStreams, node.Socks: noStreams,
		},
		SIP008: {node.Shadowsocks: noStreams},
	}
)

// outdated 判断节点是否只因客户端版本过低而不能使用，用于 supports 为真的节点。
func (c Client) outdated(s *db.Server) bool {
	return c.app != nil && slices.ContainsFunc(featuresOf(s), func(f feature) bool {
		minimum, ok := c.app.minimum[f]
		return ok && c.version.before(minimum)
	})
}

// supports 判断客户端的新版能否连接该节点。不能表达的节点必须剔除，而不是输出一个连不上的节点。
func (c Client) supports(s *db.Server) bool {
	t, ok := capabilities[c.Format][s.Protocol]
	config := s.Config
	tls := config.UsesTLS(s.Protocol)
	if !ok || config.TLSType == node.TLSReality && !t.reality || config.StreamType != "" && !slices.Contains(t.streams, config.StreamType) {
		return false
	}
	if c.app != nil {
		for _, f := range featuresOf(s) {
			if minimum, ok := c.app.minimum[f]; ok && minimum == never {
				return false
			}
		}
	}
	switch c.Format {
	case Links:
		return s.Protocol != node.Socks || !tls
	case ClashMeta, Clash, Stash:
		if c.Format == Clash && config.Is2022() || c.Format == Stash && config.Transport == node.TransportUDP {
			return false
		}
		// 这几种客户端的 socks5 不能设置 SNI，总是按节点地址校验证书
		return s.Protocol != node.Socks || !tls || s.Client.SNI == s.Host || s.Client.AllowInsecure
	case SingBox:
		// HTTP 传输加 TLS 后是 HTTP/2，不是 HTTP/1.1 伪装；socks 没有 TLS 参数
		return s.Client.Encryption == "" && !(tls && (config.StreamType == node.StreamHTTP || s.Protocol == node.Socks))
	case Shadowrocket:
		return s.Client.Encryption == "" && (s.Protocol != node.Socks || !tls) &&
			(config.XHTTPSettings == nil || config.XHTTPSettings.Extra == nil)
	case QuantumultX:
		if s.Client.Encryption != "" || tls && config.StreamType == node.StreamHTTP {
			return false
		}
		// WebSocket 加 TLS 时 obfs-host 同时用作 SNI 和 Host 请求头
		return config.StreamType != node.StreamWS || !tls || endpoint{server: s}.host() == s.Client.SNI
	case Loon:
		return s.Client.Encryption == "" && !(tls && config.StreamType == node.StreamHTTP)
	case Surge, Surfboard:
		return true
	case SIP008:
		return !config.Is2022()
	default:
		panic("未知订阅格式：" + string(c.Format))
	}
}
