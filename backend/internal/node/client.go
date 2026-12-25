package node

import (
	"database/sql/driver"
	"regexp"
	"slices"
	"strconv"

	"goboard/internal/httpx"
)

// Client 是只影响客户端订阅、不下发给节点的参数。
type Client struct {
	// SNI 在 Reality 节点上可以留空，此时使用 server_names 的第一个
	SNI string `json:"sni,omitempty"`
	// Host 是 ws、http、h2 传输的 Host 请求头，留空时使用 SNI 或节点地址
	Host string `json:"host,omitempty"`
	// ALPN 留空时由客户端决定
	ALPN []string `json:"alpn,omitempty"`
	// Fingerprint 是 uTLS 指纹，留空时使用 chrome
	Fingerprint   string `json:"fingerprint,omitempty"`
	AllowInsecure bool   `json:"allow_insecure,omitempty"`
	Encryption    string `json:"encryption,omitempty"`

	// Ports 是端口范围，如 20000-30000，需要在节点上把这些端口转发到监听端口。
	// Hysteria 在范围内跳跃，其他协议为每个用户固定选用一个
	Ports string `json:"ports,omitempty"`
	// HopInterval 是端口跳跃的间隔秒数
	HopInterval int `json:"hop_interval,omitempty"`
	// UpMbps、DownMbps 是 Hysteria 客户端声明的带宽
	UpMbps   int `json:"up_mbps,omitempty"`
	DownMbps int `json:"down_mbps,omitempty"`
	// Multiplexing 是 mieru 的多路复用级别
	Multiplexing string `json:"multiplexing,omitempty"`

	// 以下两项只用于子节点，在入口处改变父节点的 TLS，如经过 CDN 时。独立节点不能设置

	// EntryTLS 表示入口由 CDN 或反向代理提供 TLS，而父节点没有使用
	EntryTLS bool `json:"entry_tls,omitempty"`
	// NoECH 表示不使用父节点的 ECH，入口由其他程序终止 TLS 时它没有 ECH 私钥
	NoECH bool `json:"no_ech,omitempty"`
}

func (c *Client) Scan(src any) error          { return jsonColumn{c}.Scan(src) }
func (c Client) Value() (driver.Value, error) { return jsonColumn{c}.Value() }

const FingerprintNone = "none"

var (
	fingerprints = []string{"chrome", "firefox", "safari", "ios", "android", "edge", "360", "qq", "random", "randomized", FingerprintNone}
	multiplexing = []string{"MULTIPLEXING_OFF", "MULTIPLEXING_LOW", "MULTIPLEXING_MIDDLE", "MULTIPLEXING_HIGH"}
	portsPattern = regexp.MustCompile(`^([0-9]{1,5})-([0-9]{1,5})$`)
)

// ValidFingerprint 判断是否为支持的 uTLS 指纹。
func ValidFingerprint(name string) bool { return slices.Contains(fingerprints, name) }

// applicable 只保留对该配置有意义的字段。
func (c Client) applicable(p Protocol, config Config) Client {
	tls, reality := config.UsesTLS(p), config.TLSType == TLSReality
	out := Client{Ports: c.Ports}
	if tls {
		out.SNI, out.AllowInsecure = c.SNI, c.AllowInsecure
	}
	if reality {
		out.SNI = c.SNI
	}
	switch p {
	case VMess, VLess, Trojan, AnyTLS:
		if tls || reality {
			out.Fingerprint = c.Fingerprint
		}
		switch config.StreamType {
		case StreamTCP, "": // AnyTLS 没有传输方式
			if tls {
				out.ALPN = c.ALPN
			}
		case StreamXHTTP:
			if tls {
				out.ALPN = c.ALPN
			}
		case StreamHTTP, StreamWS, StreamH2:
			out.Host = c.Host
		case StreamGRPC:
		default:
			panic("未知传输方式：" + config.StreamType)
		}
		if config.Decryption != "" {
			out.Encryption = c.Encryption
		}
	case Hysteria:
		out.HopInterval, out.UpMbps, out.DownMbps = c.HopInterval, c.UpMbps, c.DownMbps
	case Mieru:
		out.Multiplexing = c.Multiplexing
	case Shadowsocks, Socks:
	default:
		panic("未知节点协议：" + string(p))
	}
	return out
}

func (c Client) validate(p Protocol, config Config) error {
	if err := rejectUnused(c.applicable(p, config), c); err != nil {
		return err
	}
	if config.UsesTLS(p) && !hostnamePattern.MatchString(c.SNI) {
		return httpx.Invalid("使用 TLS 时需要填写正确的 SNI 域名")
	}
	if config.TLSType == TLSReality {
		if c.SNI != "" && !slices.Contains(config.ServerNames, c.SNI) {
			return httpx.Invalid("SNI 应为 Reality 域名之一")
		}
		if c.Fingerprint == FingerprintNone {
			return httpx.Invalid("Reality 需要使用 uTLS 指纹")
		}
	}
	if c.Host != "" && !hostnamePattern.MatchString(c.Host) {
		return httpx.Invalid("Host 不是正确的域名")
	}
	if len(c.ALPN) > 2 {
		return httpx.Invalid("ALPN 不正确")
	}
	for _, alpn := range c.ALPN {
		if _, err := oneOf("ALPN", alpn, "h2", "http/1.1"); err != nil {
			return err
		}
	}
	if c.Fingerprint != "" {
		if _, err := oneOf("uTLS 指纹", c.Fingerprint, fingerprints...); err != nil {
			return err
		}
	}
	if c.Ports != "" {
		if from, to := c.PortRange(); from < 1 || to < from || to > 65535 {
			return httpx.Invalid("连接端口范围或端口跳跃范围的格式应为 20000-30000")
		}
	}
	if c.HopInterval != 0 && (c.Ports == "" || c.HopInterval < 5 || c.HopInterval > 3600) {
		return httpx.Invalid("端口跳跃间隔应在 5 到 3600 秒之间，且需要填写端口范围")
	}
	if c.UpMbps < 0 || c.UpMbps > 1_000_000 || c.DownMbps < 0 || c.DownMbps > 1_000_000 {
		return httpx.Invalid("客户端上行带宽与客户端下行带宽应在 0 到 1000000 之间")
	}
	if c.Multiplexing != "" {
		if _, err := oneOf("多路复用", c.Multiplexing, multiplexing...); err != nil {
			return err
		}
	}
	return nil
}

// PortRange 返回端口范围的两端，没有设置或格式不正确时均为 0。
func (c Client) PortRange() (from, to int) {
	if m := portsPattern.FindStringSubmatch(c.Ports); m != nil {
		from, _ = strconv.Atoi(m[1])
		to, _ = strconv.Atoi(m[2])
	}
	return from, to
}

// ValidateChild 校验子节点的客户端参数。留空的 SNI 沿用父节点，encryption 始终沿用父节点。
func (c Client) ValidateChild(p Protocol, config Config, parent Client) error {
	if c.Encryption != "" {
		return httpx.Invalid("子节点使用父节点的 Encryption，不需要填写")
	}
	if c.EntryTLS {
		if err := config.checkEntryTLS(p); err != nil {
			return err
		}
	}
	if c.NoECH && config.ECHKey == "" {
		return httpx.Invalid("父节点没有使用 ECH")
	}
	if c.SNI == "" {
		c.SNI = parent.SNI
	}
	config = config.entry(p, c)
	c.EntryTLS, c.NoECH = false, false
	return c.validate(p, config)
}

// checkEntryTLS 判断节点前面能否由其他程序提供 TLS。
func (c Config) checkEntryTLS(p Protocol) error {
	switch {
	case c.TLSType == TLSReality:
		return httpx.Invalid("父节点使用 Reality 时，客户端需要直接连接节点，不能使用入口 TLS")
	case p != VMess && p != VLess && p != Socks:
		return httpx.Invalid("该协议不能使用入口 TLS")
	case c.UsesTLS(p):
		return errEntryTLSUnneeded
	case c.Flow != "" && c.StreamType == StreamTCP:
		// xtls-rprx-vision 会绕过外层 TLS 直接写入 TCP 连接
		return httpx.Invalid("父节点使用 TCP 传输和 Flow 时，不能使用入口 TLS")
	default:
		return nil
	}
}

var errEntryTLSUnneeded = httpx.Invalid("父节点已使用 TLS，不需要入口 TLS")

// BreaksEntryTLS 判断节点改成该配置后，已使用入口 TLS 的子节点是否无法连接。
// 节点自己使用 TLS 时子节点直接沿用，不受影响。
func (c Config) BreaksEntryTLS(p Protocol) bool {
	err := c.checkEntryTLS(p)
	return err != nil && err != errEntryTLSUnneeded
}

// entry 返回客户端在子节点的入口处看到的配置，只用于生成订阅。
func (c Config) entry(p Protocol, child Client) Config {
	if child.EntryTLS && c.checkEntryTLS(p) == nil {
		c.TLSType = TLS
	}
	if child.NoECH {
		c.ECHKey = ""
	}
	return c
}

// Inherit 返回子节点用于生成订阅的配置与客户端参数，config 与 parent 属于父节点：去掉不适用的字段，
// 补上连接所必需而子节点没有设置的字段。
func (c Client) Inherit(p Protocol, config Config, parent Client) (Config, Client) {
	config = config.entry(p, c)
	c.Encryption = parent.Encryption
	if c.SNI == "" || config.TLSType == TLSReality && !slices.Contains(config.ServerNames, c.SNI) {
		c.SNI = parent.SNI
	}
	if c.Ports == "" {
		c.HopInterval = 0
	}
	if config.TLSType == TLSReality && c.Fingerprint == FingerprintNone {
		c.Fingerprint = ""
	}
	return config, c.applicable(p, config)
}

// ServerName 是客户端握手时使用的域名。
func (c Client) ServerName(config Config) string {
	if c.SNI == "" && config.TLSType == TLSReality {
		return config.ServerNames[0]
	}
	return c.SNI
}

// UTLS 返回客户端使用的 uTLS 指纹，关闭时为空。
func (c Client) UTLS() string {
	switch c.Fingerprint {
	case "":
		return "chrome"
	case FingerprintNone:
		return ""
	default:
		return c.Fingerprint
	}
}
