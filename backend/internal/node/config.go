// Package node 定义节点的协议配置，字段与 soga-v1 webapi 一致。
package node

import (
	"crypto/ecdh"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"goboard/internal/httpx"
)

type Protocol string

const (
	VMess       Protocol = "vmess"
	VLess       Protocol = "vless"
	Trojan      Protocol = "trojan"
	Shadowsocks Protocol = "shadowsocks"
	Hysteria    Protocol = "hysteria"
	AnyTLS      Protocol = "anytls"
	Mieru       Protocol = "mieru"
	Socks       Protocol = "socks"
)

const (
	TLSNone    = "none"
	TLS        = "tls"
	TLSReality = "reality"

	StreamTCP   = "tcp"
	StreamHTTP  = "http"
	StreamWS    = "ws"
	StreamH2    = "h2"
	StreamGRPC  = "grpc"
	StreamXHTTP = "xhttp"

	ObfsPlain      = "plain"
	ObfsHTTP       = "simple_obfs_http"
	ObfsTLS        = "simple_obfs_tls"
	ObfsSalamander = "salamander"

	FlowVision = "xtls-rprx-vision"

	TransportTCP = "TCP"
	TransportUDP = "UDP"
)

// Config 是下发给 soga 的 config 对象，各协议只使用其中一部分字段。
type Config struct {
	Port int `json:"port"`

	StreamType    string         `json:"stream_type,omitempty"`
	TLSType       string         `json:"tls_type,omitempty"`
	Path          string         `json:"path,omitempty"`
	ServiceName   string         `json:"service_name,omitempty"`
	XHTTPSettings *XHTTPSettings `json:"xhttp_settings,omitempty"`
	ECHKey        string         `json:"ech_key,omitempty"`

	Flow        string   `json:"flow,omitempty"`
	Decryption  string   `json:"decryption,omitempty"`
	ServerNames []string `json:"server_names,omitempty"`
	PrivateKey  string   `json:"private_key,omitempty"`
	ShortIDs    []string `json:"short_ids,omitempty"`
	Dest        string   `json:"dest,omitempty"`

	Cipher   string `json:"cipher,omitempty"`
	Password string `json:"password,omitempty"`
	Host     string `json:"host,omitempty"`

	Obfs         string `json:"obfs,omitempty"`
	ObfsPassword string `json:"obfs_password,omitempty"`
	UpMbps       int    `json:"up_mbps,omitempty"`
	DownMbps     int    `json:"down_mbps,omitempty"`

	PaddingScheme  []string `json:"padding_scheme,omitempty"`
	Transport      string   `json:"transport,omitempty"`
	TrafficPattern string   `json:"traffic_pattern,omitempty"`
}

func (c *Config) Scan(src any) error          { return jsonColumn{c}.Scan(src) }
func (c Config) Value() (driver.Value, error) { return jsonColumn{c}.Value() }

type jsonColumn struct{ v any }

func (j jsonColumn) Scan(src any) error {
	b, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("JSON 列类型不正确：%T", src)
	}
	return json.Unmarshal(b, j.v)
}

func (j jsonColumn) Value() (driver.Value, error) {
	b, err := json.Marshal(j.v)
	return string(b), err
}

var (
	hostnamePattern = regexp.MustCompile(`^(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)(\.(?i:[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?))*$`)
	// 出现在 URL、YAML 和请求头里的自由文本，只允许可见 ASCII
	tokenPattern   = regexp.MustCompile(`^[\x21-\x7e]{1,256}$`)
	pathPattern    = regexp.MustCompile(`^/[\x21-\x7e]{0,255}$`)
	paddingPattern = regexp.MustCompile(`^[0-9]{1,3}=(c|[0-9]{1,5}-[0-9]{1,5})(,(c|[0-9]{1,5}-[0-9]{1,5}))*$`)
	shortIDPattern = regexp.MustCompile(`^([0-9a-f]{2}){1,8}$`)
)

// ValidHost 判断是否为域名或 IP。
func ValidHost(s string) bool {
	if len(s) > 253 {
		return false
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Zone() == ""
	}
	return hostnamePattern.MatchString(s)
}

// Normalize 校验配置，并为留空的密钥类字段生成随机值。
func (c Config) Normalize(p Protocol, client Client) (Config, Client, error) {
	if c.Port < 1 || c.Port > 65535 {
		return c, client, httpx.Invalid("监听端口应在 1 到 65535 之间")
	}
	if c.Decryption == "none" {
		c.Decryption = ""
	}
	if p == Trojan && c.TLSType == "" {
		c.TLSType = TLS
	}
	out := Config{Port: c.Port}
	var err error
	switch p {
	case VMess:
		err = out.copyTLS(c, TLSNone, TLS)
		if err == nil {
			err = out.copyStream(c, StreamTCP, StreamHTTP, StreamWS, StreamH2, StreamGRPC)
		}
	case VLess:
		err = out.copyTLS(c, TLSNone, TLS, TLSReality)
		if err == nil {
			err = out.copyStream(c, StreamTCP, StreamHTTP, StreamWS, StreamH2, StreamGRPC, StreamXHTTP)
		}
		if err == nil {
			err = out.copyVLess(c, &client)
		}
	case Trojan:
		err = out.copyTLS(c, TLS, TLSReality)
		if err == nil {
			err = out.copyStream(c, StreamTCP, StreamHTTP, StreamWS, StreamH2, StreamGRPC)
		}
	case Shadowsocks:
		err = out.copyShadowsocks(c)
	case Hysteria:
		err = out.copyHysteria(c)
	case AnyTLS:
		err = out.copyTLS(c, TLS, TLSReality)
		if err == nil {
			err = out.copyPadding(c)
		}
	case Mieru:
		out.Transport, err = oneOf("传输协议", c.Transport, TransportTCP, TransportUDP)
		if err == nil {
			err = out.copyTrafficPattern(c)
		}
	case Socks:
		err = out.copyTLS(c, TLSNone, TLS)
	default:
		err = httpx.Invalid("不支持的节点协议")
	}
	if err == nil {
		err = out.copyECH(p, c)
	}
	if err == nil {
		err = rejectUnused(out, c)
	}
	if err == nil {
		err = client.validate(p, out)
	}
	return out, client, err
}

// UsesTLS 表示节点使用自己的证书，客户端需要按 SNI 校验；Reality 不属于这种情况。
func (c Config) UsesTLS(p Protocol) bool {
	switch p {
	case Hysteria:
		return true
	case Trojan:
		// 数据库中早期的 Trojan 节点没有 tls_type
		return c.TLSType != TLSReality
	case VMess, VLess, AnyTLS, Socks:
		return c.TLSType == TLS
	case Shadowsocks, Mieru:
		return false
	default:
		return false
	}
}

// rejectUnused 要求 in 中每个有值的字段都被 out 采用，避免填了却不生效。
func rejectUnused[T Config | Client](out, in T) error {
	got, want := reflect.ValueOf(out), reflect.ValueOf(in)
	for i := range want.NumField() {
		if field := want.Field(i); !field.IsZero() && !(field.Kind() == reflect.Slice && field.Len() == 0) && got.Field(i).IsZero() {
			name, _, _ := strings.Cut(want.Type().Field(i).Tag.Get("json"), ",")
			return httpx.Invalidf("当前协议或传输方式不使用字段 %s", name)
		}
	}
	return nil
}

func (c *Config) copyTLS(in Config, allowed ...string) (err error) {
	if c.TLSType, err = oneOf("TLS 类型", in.TLSType, allowed...); err != nil {
		return err
	}
	return c.copyReality(in)
}

func (c *Config) copyStream(in Config, allowed ...string) (err error) {
	if c.StreamType, err = oneOf("传输方式", in.StreamType, allowed...); err != nil {
		return err
	}
	switch c.StreamType {
	case StreamTCP:
	case StreamHTTP:
		if c.TLSType == TLSReality {
			return httpx.Invalid("Reality 只支持 TCP、gRPC 和 XHTTP 传输")
		}
		return c.copyPath(in)
	case StreamWS:
		if c.TLSType == TLSReality {
			return httpx.Invalid("Reality 只支持 TCP、gRPC 和 XHTTP 传输")
		}
		return c.copyPath(in)
	case StreamH2:
		if c.TLSType != TLS {
			return httpx.Invalid("HTTP/2 传输需要开启 TLS")
		}
		return c.copyPath(in)
	case StreamGRPC:
		if !tokenPattern.MatchString(in.ServiceName) {
			return httpx.Invalid("请填写 gRPC 服务名")
		}
		c.ServiceName = in.ServiceName
	case StreamXHTTP:
		if err := in.XHTTPSettings.validate(); err != nil {
			return err
		}
		c.XHTTPSettings = in.XHTTPSettings.normalize()
	}
	return nil
}

func (c *Config) copyPath(in Config) error {
	if !pathPattern.MatchString(in.Path) {
		return httpx.Invalid("传输路径需要以 / 开头")
	}
	c.Path = in.Path
	return nil
}

func (c *Config) copyVLess(in Config, client *Client) (err error) {
	if in.Decryption != "" {
		if client.Encryption, err = matchVLessKeys(in.Decryption, client.Encryption); err != nil {
			return err
		}
		c.Decryption = in.Decryption
	}
	if in.Flow != "" {
		direct := c.StreamType == StreamTCP && c.TLSType != TLSNone
		if in.Flow != FlowVision || !direct && c.Decryption == "" {
			return httpx.Invalid("Flow 只能是 xtls-rprx-vision，且需要 TCP 传输加 TLS 或 Reality，或者填写 Decryption")
		}
		c.Flow = in.Flow
	}
	return nil
}

// copyPadding 校验 AnyTLS 填充方案，soga 遇到缺少 stop 的方案会改用默认方案。
func (c *Config) copyPadding(in Config) error {
	if len(in.PaddingScheme) == 0 {
		return nil
	}
	stop := false
	for _, line := range in.PaddingScheme {
		key, value, _ := strings.Cut(line, "=")
		if n, err := strconv.Atoi(value); key == "stop" && err == nil && n >= 1 && n <= 1000 {
			stop = true
			continue
		}
		if !paddingPattern.MatchString(line) {
			return httpx.Invalidf("填充方案格式不正确：%s", line)
		}
		for part := range strings.SplitSeq(value, ",") {
			low, high, ranged := strings.Cut(part, "-")
			from, _ := strconv.Atoi(low)
			to, _ := strconv.Atoi(high)
			if ranged && (from < 1 || to < from || to > 65535) {
				return httpx.Invalidf("填充方案格式不正确：%s", line)
			}
		}
	}
	if !stop || len(in.PaddingScheme) > 256 {
		return httpx.Invalid("填充方案需要包含 stop=数字，且最多 256 行")
	}
	c.PaddingScheme = in.PaddingScheme
	return nil
}

// copyECH 校验 ECH 私钥，soga 只在使用自有证书的协议上启用它。
func (c *Config) copyECH(p Protocol, in Config) error {
	if in.ECHKey == "" || p == Socks || !c.UsesTLS(p) {
		return nil
	}
	c.ECHKey = strings.TrimSpace(in.ECHKey) + "\n"
	if _, err := c.ECHConfigList(); err != nil {
		return httpx.Invalid("ECH 密钥不正确")
	}
	return nil
}

func (c *Config) copyReality(in Config) error {
	if c.TLSType != TLSReality {
		return nil
	}
	if len(in.ServerNames) == 0 || len(in.ServerNames) > 16 {
		return httpx.Invalid("Reality 域名需要填写 1 到 16 个")
	}
	for _, name := range in.ServerNames {
		if !hostnamePattern.MatchString(name) {
			return httpx.Invalidf("Reality 域名不正确：%s", name)
		}
	}
	host, port, err := net.SplitHostPort(in.Dest)
	if n, convErr := strconv.Atoi(port); err != nil || convErr != nil || n < 1 || n > 65535 || !ValidHost(host) {
		return httpx.Invalid("Reality 目标地址的格式应为 域名:端口")
	}
	key, shortIDs := in.PrivateKey, in.ShortIDs
	if key == "" {
		if key, err = newX25519Key(); err != nil {
			return err
		}
	}
	if len(shortIDs) == 0 {
		shortIDs = []string{newShortID()}
	}
	if len(shortIDs) > 16 || slices.ContainsFunc(shortIDs, func(s string) bool { return !shortIDPattern.MatchString(s) }) {
		return httpx.Invalid("Short ID 应为 2 到 16 位、长度为偶数的小写十六进制")
	}
	c.ServerNames, c.Dest, c.PrivateKey, c.ShortIDs = in.ServerNames, in.Dest, key, shortIDs
	if _, err := c.RealityPublicKey(); err != nil {
		return httpx.Invalid("Reality 私钥不是正确的 X25519 私钥")
	}
	return nil
}

// RealityPublicKey 由私钥推导客户端使用的公钥。
func (c Config) RealityPublicKey() (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c.PrivateKey)
	if err != nil {
		return "", err
	}
	key, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), nil
}

func (c *Config) copyShadowsocks(in Config) (err error) {
	c.Cipher, err = oneOf("加密方式", in.Cipher, "aes-128-gcm", "aes-192-gcm", "aes-256-gcm", "chacha20-ietf-poly1305",
		cipher2022AES128, cipher2022AES256)
	if err != nil {
		return err
	}
	if size := c.key2022Size(); size > 0 {
		c.Password = in.Password
		if c.Password == "" {
			c.Password = newPassword2022(size)
		}
		if raw, err := base64.StdEncoding.DecodeString(c.Password); err != nil || len(raw) != size {
			return httpx.Invalidf("节点密码应为 %d 字节密钥的 base64", size)
		}
	}
	if c.Obfs, err = oneOf("混淆方式", in.Obfs, ObfsPlain, ObfsHTTP, ObfsTLS); err != nil {
		return err
	}
	if c.Obfs == ObfsPlain {
		return nil
	}
	if !hostnamePattern.MatchString(in.Host) {
		return httpx.Invalid("请填写正确的混淆域名")
	}
	c.Host = in.Host
	if c.Obfs == ObfsHTTP && in.Path != "" {
		if !pathPattern.MatchString(in.Path) {
			return httpx.Invalid("混淆路径需要以 / 开头")
		}
		c.Path = in.Path
	}
	return nil
}

func (c *Config) copyHysteria(in Config) (err error) {
	if c.Obfs, err = oneOf("混淆方式", in.Obfs, ObfsPlain, ObfsSalamander); err != nil {
		return err
	}
	if c.Obfs == ObfsSalamander {
		if c.ObfsPassword = in.ObfsPassword; c.ObfsPassword == "" {
			c.ObfsPassword = newObfsPassword()
		}
		if !tokenPattern.MatchString(c.ObfsPassword) {
			return httpx.Invalid("混淆密码只能包含可见的 ASCII 字符")
		}
	}
	if in.UpMbps < 0 || in.UpMbps > 1_000_000 || in.DownMbps < 0 || in.DownMbps > 1_000_000 {
		return httpx.Invalid("节点上行带宽与节点下行带宽应在 0 到 1000000 之间")
	}
	c.UpMbps, c.DownMbps = in.UpMbps, in.DownMbps
	return nil
}

const (
	cipher2022AES128 = "2022-blake3-aes-128-gcm"
	cipher2022AES256 = "2022-blake3-aes-256-gcm"
)

// key2022Size 返回 Shadowsocks 2022 的密钥字节数，其他加密方式返回 0。
func (c Config) key2022Size() int {
	switch c.Cipher {
	case cipher2022AES128:
		return 16
	case cipher2022AES256:
		return 32
	default:
		return 0
	}
}

// Is2022 表示节点使用 Shadowsocks 2022，客户端密码为「节点密码:用户密码」。
func (c Config) Is2022() bool { return c.key2022Size() > 0 }

// UserPassword 由用户 uuid 派生该节点上的用户密码。
func (c Config) UserPassword(uuid string) string {
	size := c.key2022Size()
	if size == 0 {
		return uuid
	}
	sum := sha256.Sum256([]byte(uuid))
	return base64.StdEncoding.EncodeToString(sum[:size])
}

func oneOf(field httpx.Term, value string, allowed ...string) (string, error) {
	if !slices.Contains(allowed, value) {
		return "", httpx.Invalidf("%s应为以下之一：%s", field, strings.Join(allowed, ", "))
	}
	return value, nil
}

// ProxyGroupName 是 Clash 订阅中代理组的名称。
const ProxyGroupName = "节点选择"
