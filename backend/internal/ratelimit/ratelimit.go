// Package ratelimit 在进程内按键限制一段时间内的尝试次数。
package ratelimit

import (
	"net/netip"
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/expirable"
)

// maxKeys 限制内存占用，超出时淘汰最久未使用的键。
const maxKeys = 50_000

type Limiter struct {
	mu     sync.Mutex
	counts *expirable.LRU[string, *count]
	max    int
	window time.Duration
}

type count struct {
	n int
	// resetAt 是重新计数的时间
	resetAt time.Time
}

// New 创建限制器：同一个键从首次尝试起 window 内最多 max 次。
func New(max int, window time.Duration) *Limiter {
	return &Limiter{counts: expirable.NewLRU[string, *count](maxKeys, nil, window), max: max, window: window}
}

// Take 先占用一次尝试再执行操作，避免并发请求在计数前同时通过。返回 false 表示已超限。
func (l *Limiter) Take(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.counts.Get(key)
	if !ok {
		c = &count{resetAt: time.Now().Add(l.window)}
		l.counts.Add(key, c)
	}
	if c.n >= l.max {
		return false
	}
	c.n++
	return true
}

// Wait 返回已超限的键还要多久才能再次尝试，没有超限时为 0。
func (l *Limiter) Wait(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c, ok := l.counts.Get(key); ok && c.n >= l.max {
		return max(0, time.Until(c.resetAt))
	}
	return 0
}

// Refund 归还一次尝试，用于操作成功后不计入次数。
func (l *Limiter) Refund(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c, ok := l.counts.Get(key); ok && c.n > 0 {
		c.n--
	}
}

// Reset 清除一个键的次数。
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.counts.Remove(key)
}

// Visitors 同时按访客 IP 和所在网段限制次数，网段限制用于防止轮换地址。
type Visitors struct {
	ip, network *Limiter
}

func NewVisitors(perIP, perNetwork int, window time.Duration) *Visitors {
	return &Visitors{New(perIP, window), New(perNetwork, window)}
}

// Take 先检查网段：网段已超限时不再写入 IP 键，否则轮换地址可以把其他 IP 的计数挤出内存。
// IP 已超限时归还网段次数，避免单个 IP 耗尽整个网段的次数。
func (v *Visitors) Take(ip string) bool {
	if !v.network.Take(NetworkKey(ip)) {
		return false
	}
	if !v.ip.Take(IPKey(ip)) {
		v.network.Refund(NetworkKey(ip))
		return false
	}
	return true
}

// Wait 返回已超限的访客还要多久才能再次尝试，没有超限时为 0。
func (v *Visitors) Wait(ip string) time.Duration {
	return max(v.ip.Wait(IPKey(ip)), v.network.Wait(NetworkKey(ip)))
}

func (v *Visitors) Refund(ip string) {
	v.ip.Refund(IPKey(ip))
	v.network.Refund(NetworkKey(ip))
}

// IPKey 返回一个访客 IP 的限流键，对 IPv6 按 /64 计算：一个用户通常拥有整个 /64，按单个地址限制没有意义。
func IPKey(ip string) string { return prefixKey(ip, 32, 64) }

// NetworkKey 返回访客所在网段的限流键，IPv4 为 /24，IPv6 为 /48。
func NetworkKey(ip string) string { return prefixKey(ip, 24, 48) }

func prefixKey(ip string, v4Bits, v6Bits int) string {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	addr = addr.Unmap().WithZone("")
	bits := v6Bits
	if addr.Is4() {
		bits = v4Bits
	}
	return netip.PrefixFrom(addr, bits).Masked().String()
}
