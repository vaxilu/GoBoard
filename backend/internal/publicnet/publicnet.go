// Package publicnet 限制只能连接公网地址，用于访问管理员填写的网址，防止借此访问内网服务。
package publicnet

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// reserved 是 netip 的判断之外的非公网地址段，包括能转换到 IPv4 内网的 IPv6 地址。
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

// nat64 的后 4 个字节是 IPv4 地址，纯 IPv6 的主机用它访问 IPv4 网站。
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// Allowed 判断 ip 是否为公网地址。
func Allowed(ip netip.Addr) bool {
	ip = ip.Unmap().WithZone("")
	if b := ip.As16(); nat64.Contains(ip) {
		return Allowed(netip.AddrFrom4([4]byte(b[12:])))
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range reserved {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// ErrPrivate 在连接非公网地址时返回。
var ErrPrivate = errors.New("不允许连接内网地址")

const timeout = 10 * time.Second

// NewTransport 返回只连接公网的 Transport。地址在域名解析之后检查，不受 DNS 结果变化影响。
func NewTransport() *http.Transport {
	dialer := &net.Dialer{
		Timeout: timeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil || !Allowed(to.Addr()) {
				return ErrPrivate
			}
			return nil
		},
	}
	// 不使用环境变量中的代理，否则检查的是代理的地址
	return &http.Transport{
		DialContext: dialer.DialContext, ForceAttemptHTTP2: true, TLSHandshakeTimeout: timeout,
		ResponseHeaderTimeout: time.Minute, MaxResponseHeaderBytes: 64 << 10, IdleConnTimeout: time.Minute,
	}
}
