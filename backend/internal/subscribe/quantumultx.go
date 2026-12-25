package subscribe

import (
	"fmt"
	"net"
	"strconv"

	"goboard/internal/node"
)

// quantumultX 返回 Quantumult X 的节点订阅，每行一个节点，整体 base64 编码。
func (r *Request) quantumultX() []byte {
	return encodeBase64(joinLines(collect(r, lineName, quantumultXServer)))
}

func quantumultXServer(e endpoint) (string, bool, error) {
	s := e.server
	c, client, uuid := s.Config, s.Client, e.user.Uuid
	l := &lineBuilder{}
	header := func(kind string) { l.set(kind, net.JoinHostPort(s.Host, strconv.Itoa(int(e.port())))) }
	switch s.Protocol {
	case node.Shadowsocks:
		header("shadowsocks")
		l.set("method", c.Cipher, "password", e.shadowsocksPassword())
		switch c.Obfs {
		case node.ObfsPlain:
		case node.ObfsHTTP:
			l.set("obfs", "http", "obfs-host", c.Host)
			if c.Path != "" {
				l.set("obfs-uri", c.Path)
			}
		case node.ObfsTLS:
			l.set("obfs", "tls", "obfs-host", c.Host)
		default:
			return "", false, fmt.Errorf("未知混淆方式：%s", c.Obfs)
		}
	case node.VMess:
		header("vmess")
		l.set("method", "aes-128-gcm", "password", uuid)
	case node.VLess:
		header("vless")
		l.set("method", "none", "password", uuid)
		if c.Flow != "" {
			l.set("vless-flow", c.Flow)
		}
	case node.Trojan:
		header("trojan")
		l.set("password", uuid)
	case node.AnyTLS:
		header("anytls")
		l.set("password", uuid)
	case node.Socks:
		header("socks5")
		l.set("username", e.username(), "password", uuid)
	case node.Hysteria, node.Mieru:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("未知节点协议：%s", s.Protocol)
	}
	reality := c.TLSType == node.TLSReality
	tls := reality || c.UsesTLS(s.Protocol)
	switch c.StreamType {
	case "", node.StreamTCP:
		if !tls {
			break
		}
		// vmess 与 vless 把 TLS 写成混淆方式，其余协议是单独的参数
		if s.Protocol == node.VMess || s.Protocol == node.VLess {
			l.set("obfs", "over-tls", "obfs-host", client.ServerName(c))
		} else {
			l.set("over-tls", "true", "tls-host", client.ServerName(c))
		}
	case node.StreamHTTP:
		l.set("obfs", "http", "obfs-host", e.host(), "obfs-uri", c.Path)
	case node.StreamWS:
		obfs := "ws"
		if tls {
			obfs = "wss"
		}
		l.set("obfs", obfs, "obfs-host", e.host(), "obfs-uri", c.Path)
	case node.StreamH2, node.StreamGRPC, node.StreamXHTTP:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("未知传输方式：%s", c.StreamType)
	}
	if reality {
		key, shortID, err := e.reality()
		if err != nil {
			return "", false, err
		}
		l.set("reality-base64-pubkey", key, "reality-hex-shortid", shortID)
	} else if tls {
		l.set("tls-verification", strconv.FormatBool(!client.AllowInsecure))
	}
	l.set("udp-relay", "true", "tag", e.name)
	return l.join(", ")
}
