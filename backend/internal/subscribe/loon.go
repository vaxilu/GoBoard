package subscribe

import (
	"fmt"
	"strconv"
	"strings"

	"goboard/internal/node"
)

// loon 返回 Loon 的节点订阅，每行一个节点。
func (r *Request) loon() []byte {
	return []byte(joinLines(collect(r, lineName, loonProxy)))
}

func loonProxy(e endpoint) (string, bool, error) {
	s := e.server
	c, client, uuid := s.Config, s.Client, e.user.Uuid
	l := &lineBuilder{quotes: true}
	header := func(kind string) { l.add(kind, s.Host, strconv.Itoa(int(e.port()))) }
	switch s.Protocol {
	case node.Shadowsocks:
		header("Shadowsocks")
		l.add(c.Cipher)
		l.quoted(e.shadowsocksPassword())
		switch c.Obfs {
		case node.ObfsPlain:
		case node.ObfsHTTP:
			l.set("obfs-name", "http", "obfs-host", c.Host)
			if c.Path != "" {
				l.set("obfs-uri", c.Path)
			}
		case node.ObfsTLS:
			l.set("obfs-name", "tls", "obfs-host", c.Host)
		default:
			return "", false, fmt.Errorf("未知混淆方式：%s", c.Obfs)
		}
	case node.VMess:
		header("vmess")
		l.add("auto")
		l.quoted(uuid)
		l.set("transport", c.StreamType, "alterId", "0")
	case node.VLess:
		header("VLESS")
		l.quoted(uuid)
		l.set("transport", c.StreamType)
		if c.Flow != "" {
			l.set("flow", c.Flow)
		}
	case node.Trojan:
		header("trojan")
		l.quoted(uuid)
		l.set("transport", c.StreamType)
	case node.Hysteria:
		header("Hysteria2")
		l.quoted(uuid)
		if c.Obfs == node.ObfsSalamander {
			l.set("salamander-password", c.ObfsPassword)
		}
		if client.DownMbps > 0 {
			l.set("download-bandwidth", strconv.Itoa(client.DownMbps))
		}
		if client.Ports != "" {
			l.quotedPair("server-ports", strings.Replace(client.Ports, "-", ":", 1))
			if client.HopInterval > 0 {
				l.set("hop-interval", strconv.Itoa(client.HopInterval))
			}
		}
	case node.AnyTLS:
		header("AnyTLS")
		l.quoted(uuid)
	case node.Socks:
		header("socks5")
		l.add(e.username())
		l.quoted(uuid)
	case node.Mieru:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("未知节点协议：%s", s.Protocol)
	}
	switch c.StreamType {
	case "", node.StreamTCP:
	case node.StreamWS, node.StreamHTTP:
		l.set("path", c.Path, "host", e.host())
	case node.StreamGRPC:
		l.set("grpc-service-name", c.ServiceName)
	case node.StreamH2, node.StreamXHTTP:
		return "", false, nil
	default:
		return "", false, fmt.Errorf("未知传输方式：%s", c.StreamType)
	}
	reality := c.TLSType == node.TLSReality
	if reality || c.UsesTLS(s.Protocol) {
		if s.Protocol == node.VMess || s.Protocol == node.VLess || s.Protocol == node.Socks {
			l.set("over-tls", "true")
		}
		l.set("sni", client.ServerName(c))
		if client.AllowInsecure {
			l.set("skip-cert-verify", "true")
		}
	}
	if reality {
		key, shortID, err := e.reality()
		if err != nil {
			return "", false, err
		}
		l.quotedPair("public-key", key)
		l.set("short-id", shortID)
	}
	l.set("udp", "true")
	line, ok, err := l.join(",")
	return e.name + " = " + line, ok, err
}
