package subscribe

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"goboard/internal/node"
)

// shadowrocket 返回 Shadowrocket 的节点订阅，每行一个链接，整体 base64 编码。首行显示流量与到期时间。
// 该客户端没有公开的格式说明，vmess、vless、trojan 与 hysteria2 的写法和参数名依据 Xboard。
func (r *Request) shadowrocket() []byte {
	status := fmt.Sprintf("STATUS=已用 %s / %s，到期 %s\n",
		gigabytes(r.User.Upload+r.User.Download), gigabytes(r.User.TrafficLimit), r.expiry())
	return encodeBase64(status + joinLines(collect(r, anyName, func(e endpoint) (string, bool, error) {
		line, err := rocketLink{link{e}}.render()
		return line, true, err
	})))
}

type rocketLink struct{ link }

func (l rocketLink) render() (string, error) {
	switch l.server.Protocol {
	case node.VMess:
		return l.encoded("vmess", url.Values{"alterId": {"0"}})
	case node.VLess:
		q := url.Values{}
		if l.server.Config.Flow != "" {
			// 2 表示 xtls-rprx-vision
			q.Set("xtls", "2")
		}
		return l.encoded("vless", q)
	case node.Trojan:
		return l.trojan()
	case node.Hysteria:
		client := l.server.Client
		q := url.Values{"peer": {client.SNI}}
		for name, value := range map[string]int{"upmbps": client.UpMbps, "downmbps": client.DownMbps, "keepalive": client.HopInterval} {
			if value > 0 {
				q.Set(name, strconv.Itoa(value))
			}
		}
		return l.hysteria(q)
	case node.Shadowsocks, node.AnyTLS, node.Socks:
		return l.link.render()
	case node.Mieru:
		return "", fmt.Errorf("Shadowrocket 不支持 mieru")
	default:
		return "", fmt.Errorf("未知节点协议：%s", l.server.Protocol)
	}
}

// encoded 返回把凭据和地址一起编码的链接。
func (l rocketLink) encoded(scheme string, q url.Values) (string, error) {
	q.Set("remark", l.name)
	l.setTransport(q)
	if err := l.setTLS(q); err != nil {
		return "", err
	}
	address := "auto:" + l.user.Uuid + "@" + net.JoinHostPort(l.server.Host, strconv.Itoa(int(l.port())))
	return scheme + "://" + base64.RawURLEncoding.EncodeToString([]byte(address)) + "?" + spaceAsPercent.Replace(q.Encode()), nil
}

func (l rocketLink) trojan() (string, error) {
	c := l.server.Config
	q := url.Values{}
	if c.StreamType == node.StreamWS {
		q.Set("plugin", "obfs-local;obfs=websocket;obfs-host="+l.host()+";obfs-uri="+strings.ReplaceAll(c.Path, ";", "%3B"))
	} else {
		l.setTransport(q)
	}
	if err := l.setTLS(q); err != nil {
		return "", err
	}
	q.Del("tls")
	if c.TLSType == node.TLSReality {
		q.Set("security", "reality")
	}
	return l.url("trojan", l.user.Uuid, q), nil
}

func (l rocketLink) setTransport(q url.Values) {
	c := l.server.Config
	switch c.StreamType {
	case node.StreamTCP:
	case node.StreamHTTP, node.StreamH2:
		q.Set("obfs", c.StreamType)
		q.Set("path", c.Path)
		q.Set("obfsParam", l.host())
	case node.StreamWS:
		q.Set("obfs", "websocket")
		q.Set("path", c.Path)
		q.Set("obfsParam", l.host())
	case node.StreamGRPC:
		q.Set("obfs", "grpc")
		q.Set("path", c.ServiceName)
	case node.StreamXHTTP:
		q.Set("obfs", "xhttp")
		q.Set("path", c.XHTTPSettings.Path)
		q.Set("mode", c.XHTTPSettings.Mode)
		if c.XHTTPSettings.Host != "" {
			q.Set("obfsParam", c.XHTTPSettings.Host)
		}
	default:
		panic("未知传输方式：" + c.StreamType)
	}
}

func (l rocketLink) setTLS(q url.Values) error {
	c, client := l.server.Config, l.server.Client
	reality := c.TLSType == node.TLSReality
	if !reality && !c.UsesTLS(l.server.Protocol) {
		return nil
	}
	q.Set("tls", "1")
	if fingerprint := client.UTLS(); fingerprint != "" {
		q.Set("fp", fingerprint)
	}
	if !reality {
		q.Set("peer", client.SNI)
		if client.AllowInsecure {
			q.Set("allowInsecure", "1")
		}
		return nil
	}
	key, shortID, err := l.reality()
	q.Set("sni", client.ServerName(c))
	q.Set("pbk", key)
	q.Set("sid", shortID)
	return err
}
