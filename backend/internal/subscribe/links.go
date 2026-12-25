package subscribe

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"goboard/internal/node"
)

// links 返回 base64 编码的通用链接，每行一个节点。
func (r *Request) links() []byte {
	entries := collect(r, anyName, func(e endpoint) (string, bool, error) {
		line, err := link{e}.render()
		return line, true, err
	})
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = e.value
	}
	return encodeBase64(strings.Join(lines, "\n"))
}

func encodeBase64(s string) []byte {
	return base64.StdEncoding.AppendEncode(nil, []byte(s))
}

type link struct{ endpoint }

func (l link) render() (string, error) {
	c := l.server.Config
	switch l.server.Protocol {
	case node.VMess:
		return l.vmess()
	case node.VLess:
		q := l.stream()
		q.Set("encryption", "none")
		if l.server.Client.Encryption != "" {
			q.Set("encryption", l.server.Client.Encryption)
		}
		if c.Flow != "" {
			q.Set("flow", c.Flow)
		}
		return l.withSecurity("vless", q)
	case node.Trojan:
		return l.withSecurity("trojan", l.stream())
	case node.AnyTLS:
		return l.withSecurity("anytls", url.Values{})
	case node.Hysteria:
		return l.hysteria(url.Values{})
	case node.Shadowsocks:
		return l.shadowsocks(), nil
	case node.Socks:
		info := l.username() + ":" + l.user.Uuid
		return l.url("socks", base64.RawURLEncoding.EncodeToString([]byte(info)), nil), nil
	case node.Mieru:
		return "", errors.New("mieru 没有通用链接格式")
	default:
		return "", fmt.Errorf("未知节点协议：%s", l.server.Protocol)
	}
}

// hysteria 返回 Hysteria 2 的链接，q 是客户端特有的参数。
func (l link) hysteria(q url.Values) (string, error) {
	c, client := l.server.Config, l.server.Client
	q.Set("sni", client.SNI)
	if client.AllowInsecure {
		q.Set("insecure", "1")
	}
	if client.Ports != "" {
		q.Set("mport", client.Ports)
	}
	if err := l.setECH(q); err != nil {
		return "", err
	}
	if c.Obfs == node.ObfsSalamander {
		q.Set("obfs", c.Obfs)
		q.Set("obfs-password", c.ObfsPassword)
	}
	return l.url("hysteria2", l.user.Uuid, q), nil
}

// url 拼接链接，user 是已编码的用户信息。
func (l link) url(scheme, user string, q url.Values) string {
	u := scheme + "://" + user + "@" + net.JoinHostPort(l.server.Host, strconv.Itoa(int(l.port())))
	if len(q) > 0 {
		u += "?" + spaceAsPercent.Replace(q.Encode())
	}
	return u + "#" + escape(l.name)
}

// 标准库按表单规则把空格编码为 +，部分客户端会原样保留，原有的 + 此时已是 %2B
var spaceAsPercent = strings.NewReplacer("+", "%20")

// escape 编码字母、数字和 -_.~ 以外的全部字符。url.User 会保留 + 和 =，部分客户端会把 + 解成空格。
func escape(s string) string { return spaceAsPercent.Replace(url.QueryEscape(s)) }

// stream 返回传输方式参数。
func (l link) stream() url.Values {
	c := l.server.Config
	q := url.Values{"type": {c.StreamType}}
	switch c.StreamType {
	case node.StreamTCP:
	case node.StreamHTTP:
		// 分享链接里 type=http 指 HTTP/2，HTTP/1.1 伪装是 tcp 的头部类型
		q.Set("type", "tcp")
		q.Set("headerType", "http")
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamH2:
		q.Set("type", "http")
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamWS:
		q.Set("path", c.Path)
		q.Set("host", l.host())
	case node.StreamGRPC:
		q.Set("serviceName", c.ServiceName)
	case node.StreamXHTTP:
		q.Set("path", c.XHTTPSettings.Path)
		q.Set("mode", c.XHTTPSettings.Mode)
		if c.XHTTPSettings.Host != "" {
			q.Set("host", c.XHTTPSettings.Host)
		}
		if c.XHTTPSettings.Extra != nil {
			extra, err := json.Marshal(c.XHTTPSettings.Extra)
			if err != nil {
				panic(err)
			}
			q.Set("extra", string(extra))
		}
	default:
		panic("未知传输方式：" + c.StreamType)
	}
	return q
}

func (l link) setECH(q url.Values) error {
	ech, err := l.server.Config.ECHConfigList()
	if ech != nil {
		q.Set("ech", base64.StdEncoding.EncodeToString(ech))
	}
	return err
}

func (l link) withSecurity(scheme string, q url.Values) (string, error) {
	c, client := l.server.Config, l.server.Client
	switch {
	case c.UsesTLS(l.server.Protocol):
		q.Set("security", "tls")
		q.Set("sni", client.SNI)
		if fingerprint := client.UTLS(); fingerprint != "" {
			q.Set("fp", fingerprint)
		}
		if len(client.ALPN) > 0 {
			q.Set("alpn", strings.Join(client.ALPN, ","))
		}
		if client.AllowInsecure {
			// 各客户端读取的参数名不同
			q.Set("allowInsecure", "1")
			q.Set("insecure", "1")
		}
		if err := l.setECH(q); err != nil {
			return "", err
		}
	case c.TLSType == node.TLSReality:
		key, shortID, err := l.reality()
		if err != nil {
			return "", err
		}
		q.Set("security", "reality")
		q.Set("sni", client.ServerName(c))
		q.Set("fp", client.UTLS())
		q.Set("pbk", key)
		q.Set("sid", shortID)
	default:
		q.Set("security", "none")
	}
	return l.url(scheme, l.user.Uuid, q), nil
}

func (l link) vmess() (string, error) {
	c, client := l.server.Config, l.server.Client
	// 该格式没有 ECH 字段，不带 ECH 的连接 soga 同样接受
	q := l.stream()
	v := map[string]string{
		"v": "2", "ps": l.name, "add": l.server.Host, "port": strconv.Itoa(int(l.port())),
		"id": l.user.Uuid, "aid": "0", "scy": "auto", "net": c.StreamType, "type": cmp.Or(q.Get("headerType"), "none"),
		"host": "", "path": "", "tls": "", "sni": "",
	}
	if c.StreamType == node.StreamHTTP {
		v["net"] = "tcp"
	}
	v["host"], v["path"] = q.Get("host"), q.Get("path")
	if c.StreamType == node.StreamGRPC {
		v["path"] = c.ServiceName
	}
	if c.TLSType == node.TLS {
		v["tls"], v["sni"], v["fp"], v["alpn"] = "tls", client.SNI, client.UTLS(), strings.Join(client.ALPN, ",")
		if client.AllowInsecure {
			v["allowInsecure"] = "1"
		}
	}
	b, err := json.Marshal(v)
	return "vmess://" + base64.StdEncoding.EncodeToString(b), err
}

func (l link) shadowsocks() string {
	c := l.server.Config
	password := l.shadowsocksPassword()
	// SIP002 规定 AEAD 用 base64 编码用户信息，SIP022（2022 系列）规定用百分号编码
	user := base64.RawURLEncoding.EncodeToString([]byte(c.Cipher + ":" + password))
	if c.Is2022() {
		user = escape(c.Cipher) + ":" + escape(password)
	}
	var q url.Values
	if options := simpleObfs(c); options != "" {
		q = url.Values{"plugin": {"obfs-local;" + options}}
	}
	return l.url("ss", user, q)
}
