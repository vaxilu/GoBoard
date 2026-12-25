// Package online 在内存中保存节点状态与用户在线 IP，进程重启后由节点的下一次上报恢复。
package online

import (
	"net/netip"
	"sync"
	"time"
)

// minTTL 是节点或在线 IP 未更新时的最短有效期，间隔较长时为两个间隔。
const minTTL = 5 * time.Minute

// Intervals 是节点拉取配置与上报数据的间隔。
type Intervals struct {
	Pull, Push time.Duration
}

func (i Intervals) pullTTL() time.Duration { return max(minTTL, 2*i.Pull) }
func (i Intervals) pushTTL() time.Duration { return max(minTTL, 2*i.Push) }

type Status struct {
	CPU       float64 `json:"cpu"`
	MemUsed   uint64  `json:"mem_used"`
	MemTotal  uint64  `json:"mem_total"`
	SwapUsed  uint64  `json:"swap_used"`
	SwapTotal uint64  `json:"swap_total"`
	DiskUsed  uint64  `json:"disk_used"`
	DiskTotal uint64  `json:"disk_total"`
	Uptime    uint64  `json:"uptime"`
}

type serverState struct {
	lastSeen time.Time
	lastPull time.Time
	lastPush time.Time
	status   *Status
	alive    map[int64][]netip.Addr
	aliveAt  time.Time
}

func (s *serverState) users(now time.Time, ttl time.Duration) map[int64][]netip.Addr {
	if now.Sub(s.aliveAt) > ttl {
		return nil
	}
	return s.alive
}

type Tracker struct {
	mu      sync.RWMutex
	servers map[int64]*serverState
	now     func() time.Time
	// intervals 返回当前设置的间隔
	intervals func() Intervals
}

func NewTracker(intervals func() Intervals) *Tracker {
	return &Tracker{servers: map[int64]*serverState{}, now: time.Now, intervals: intervals}
}

func (t *Tracker) update(serverID int64, fn func(s *serverState, now time.Time)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s := t.servers[serverID]
	if s == nil {
		s = &serverState{}
		t.servers[serverID] = s
	}
	s.lastSeen = t.now()
	fn(s, s.lastSeen)
}

// Touch 记录节点刚刚有过请求。
func (t *Tracker) Touch(serverID int64) {
	t.update(serverID, func(*serverState, time.Time) {})
}

// Pulled 记录节点拉取了配置或用户。
func (t *Tracker) Pulled(serverID int64) {
	t.update(serverID, func(s *serverState, now time.Time) { s.lastPull = now })
}

// Pushed 记录节点上报了流量。没有用户使用时 soga 不上报。
func (t *Tracker) Pushed(serverID int64) {
	t.update(serverID, func(s *serverState, now time.Time) { s.lastPush = now })
}

func (t *Tracker) SetStatus(serverID int64, status Status) {
	t.update(serverID, func(s *serverState, _ time.Time) { s.status = &status })
}

// SetAlive 用本次上报覆盖该节点的在线 IP，调用后不得再修改 alive。
func (t *Tracker) SetAlive(serverID int64, alive map[int64][]netip.Addr) {
	t.update(serverID, func(s *serverState, now time.Time) { s.alive, s.aliveAt = alive, now })
}

func (t *Tracker) Forget(serverID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.servers, serverID)
}

// Purge 释放过期的在线 IP 占用的内存。
func (t *Tracker) Purge() {
	t.mu.Lock()
	defer t.mu.Unlock()
	now, ttl := t.now(), t.intervals().pushTTL()
	for _, s := range t.servers {
		if s.users(now, ttl) == nil {
			s.alive = nil
		}
	}
}

// State 是节点的在线状态。
type State string

const (
	Offline State = "offline"
	// Idle 是在线但近期没有上报流量，通常是没有用户在使用
	Idle   State = "idle"
	Normal State = "normal"
)

// ServerInfo 是一个节点的在线信息，时间在从未发生过时为 nil。
type ServerInfo struct {
	State       State
	LastSeen    *time.Time
	LastPull    *time.Time
	LastPush    *time.Time
	OnlineUsers int
	Status      *Status
}

func (t *Tracker) Server(id int64) ServerInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()
	s := t.servers[id]
	if s == nil {
		return ServerInfo{State: Offline}
	}
	now, state, intervals := t.now(), Offline, t.intervals()
	switch {
	case now.Sub(s.lastPush) <= intervals.pushTTL():
		state = Normal
	case now.Sub(s.lastPull) <= intervals.pullTTL(), now.Sub(s.lastSeen) <= intervals.pushTTL():
		state = Idle
	}
	return ServerInfo{
		State:       state,
		LastSeen:    utc(s.lastSeen),
		LastPull:    utc(s.lastPull),
		LastPush:    utc(s.lastPush),
		OnlineUsers: len(s.users(now, intervals.pushTTL())),
		Status:      s.status,
	}
}

func utc(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	at = at.UTC()
	return &at
}

// Devices 返回用户在所有节点上的不同 IP 数。
func (t *Tracker) Devices(userID int64) int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	now, ttl, seen := t.now(), t.intervals().pushTTL(), map[netip.Addr]struct{}{}
	for _, s := range t.servers {
		for _, ip := range s.users(now, ttl)[userID] {
			seen[ip] = struct{}{}
		}
	}
	return len(seen)
}

// DeviceCounts 返回全部在线用户的不同 IP 数。
func (t *Tracker) DeviceCounts() map[int64]int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	type device struct {
		user int64
		ip   netip.Addr
	}
	now, ttl, seen, counts := t.now(), t.intervals().pushTTL(), map[device]struct{}{}, map[int64]int{}
	for _, s := range t.servers {
		for id, ips := range s.users(now, ttl) {
			for _, ip := range ips {
				if _, ok := seen[device{id, ip}]; !ok {
					seen[device{id, ip}] = struct{}{}
					counts[id]++
				}
			}
		}
	}
	return counts
}

// OnlineUsers 返回全站在线用户数。
func (t *Tracker) OnlineUsers() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	now, ttl, seen := t.now(), t.intervals().pushTTL(), map[int64]struct{}{}
	for _, s := range t.servers {
		for id := range s.users(now, ttl) {
			seen[id] = struct{}{}
		}
	}
	return len(seen)
}
