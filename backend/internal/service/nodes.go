package service

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/queue"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Nodes 实现节点对接所需的业务：下发用户、接收流量与审计上报。
type Nodes struct {
	store    *store.Store
	settings *SettingsStore
	tracker  *online.Tracker
	routes   *Routes
	queue    *queue.Queue

	flight singleflight.Group
	mu     sync.Mutex
	users  map[string]*Payload

	lastOnline lastOnline
}

func NewNodes(s *store.Store, settings *SettingsStore, tracker *online.Tracker, routes *Routes, q *queue.Queue) *Nodes {
	return &Nodes{
		store: s, settings: settings, tracker: tracker, routes: routes, queue: q, users: map[string]*Payload{},
		lastOnline: lastOnline{users: map[int64]time.Time{}},
	}
}

// Payload 是已编码的响应内容及其哈希。
type Payload struct {
	Body []byte
	ETag string
}

func NewPayload(body []byte) *Payload {
	sum := sha256.Sum256(body)
	return &Payload{Body: body, ETag: `"` + hex.EncodeToString(sum[:16]) + `"`}
}

var errNodeRejected = errors.New("节点校验失败")

// IsRejected 表示节点身份校验未通过，区别于数据库故障。
func (*Nodes) IsRejected(err error) bool { return errors.Is(err, errNodeRejected) }

// Authenticate 校验节点 ID、密钥和协议。nodeID 是管理员设置的节点 ID，子节点没有，不能用来对接。
// key 可以是节点自己的密钥，也可以是它所属的、已启用的机器的令牌。
func (n *Nodes) Authenticate(ctx context.Context, nodeID int32, key string, protocol node.Protocol) (*db.Server, error) {
	row, err := n.store.ServerByNodeID(ctx, &nodeID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	server := &row.Server
	keyMatched := subtle.ConstantTimeCompare([]byte(server.ApiKey), []byte(key)) == 1
	machineMatched := row.MachineToken.Valid && subtle.ConstantTimeCompare([]byte(row.MachineToken.String), []byte(key)) == 1
	if err != nil || !(keyMatched || machineMatched) || !server.Enabled || server.Protocol != protocol {
		return nil, errNodeRejected
	}
	n.tracker.Touch(server.ID)
	return server, nil
}

// usersCacheTTL 是用户列表的缓存时间，也是封禁、超额等变动对节点可见的最大额外延迟。
const usersCacheTTL = 5 * time.Second

// Users 返回节点可用的用户列表。权限组与凭据格式相同的节点共用结果。
func (n *Nodes) Users(ctx context.Context, server *db.Server) (*Payload, error) {
	groupIDs, err := n.groupIDs(ctx, server)
	if err != nil {
		return nil, err
	}
	stopped := server.StopOnLimit && server.TrafficLimit != nil && server.Upload+server.Download >= *server.TrafficLimit
	if len(groupIDs) == 0 || stopped {
		return NewPayload([]byte("[]")), nil
	}
	format := credentialFormat(server)
	key := fmt.Sprint(format, groupIDs)
	n.mu.Lock()
	cached := n.users[key]
	n.mu.Unlock()
	if cached != nil {
		return cached, nil
	}

	v, err, _ := n.flight.Do(key, func() (any, error) {
		// 结果由多个请求共用，不能因为首个请求断开而取消
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		p, err := n.loadUsers(ctx, server, groupIDs)
		if err != nil {
			return nil, err
		}
		n.mu.Lock()
		n.users[key] = p
		n.mu.Unlock()
		time.AfterFunc(usersCacheTTL, func() {
			n.mu.Lock()
			defer n.mu.Unlock()
			delete(n.users, key)
		})
		return p, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*Payload), nil
}

// groupIDs 返回可以使用该节点的权限组，包括它启用的子节点的。
func (n *Nodes) groupIDs(ctx context.Context, server *db.Server) ([]int64, error) {
	return n.store.ServiceGroupIDs(ctx, db.ServiceGroupIDsParams{ID: server.ID, ParentID: &server.ID})
}

// credentialFormat 标识用户凭据的格式，格式相同的节点得到的用户列表完全一致。
func credentialFormat(server *db.Server) string {
	switch server.Protocol {
	case node.VMess, node.VLess:
		return "uuid"
	case node.Trojan, node.Hysteria, node.AnyTLS:
		return "password"
	case node.Shadowsocks:
		if server.Config.Is2022() {
			return server.Config.Cipher
		}
		return "password"
	case node.Mieru, node.Socks:
		return "username"
	default:
		panic("未知节点协议：" + string(server.Protocol))
	}
}

// loadUsers 边读边编码，不在内存中保留逐个用户的对象。
func (n *Nodes) loadUsers(ctx context.Context, server *db.Server, groupIDs []int64) (*Payload, error) {
	args := make([]any, len(groupIDs))
	for i, id := range groupIDs {
		args[i] = id
	}
	rows, err := n.store.DB.QueryContext(ctx, `
		SELECT id, uuid, COALESCE(speed_limit, 0), COALESCE(device_limit, 0)
		FROM user
		WHERE plan_id IN (SELECT id FROM plan WHERE group_id IN (`+placeholders(len(args))+`))
		  AND NOT banned AND upload + download < traffic_limit
		  AND (expired_at IS NULL OR expired_at > UTC_TIMESTAMP())
		ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	buf := bytes.NewBufferString("[")
	var (
		id            int64
		uuid          sql.RawBytes
		speed, device int64
		line          []byte
	)
	for rows.Next() {
		if err := rows.Scan(&id, &uuid, &speed, &device); err != nil {
			return nil, err
		}
		line = line[:0]
		if buf.Len() > 1 {
			line = append(line, ',')
		}
		line = append(line, `{"id":`...)
		line = strconv.AppendInt(line, id, 10)
		switch server.Protocol {
		case node.VMess, node.VLess:
			line = append(line, `,"uuid":"`...)
			line = append(line, uuid...)
		case node.Mieru, node.Socks:
			line = append(line, `,"username":"`...)
			line = strconv.AppendInt(line, id, 10)
			line = append(line, `","password":"`...)
			line = append(line, uuid...)
		case node.Trojan, node.Hysteria, node.AnyTLS, node.Shadowsocks:
			line = append(line, `,"password":"`...)
			line = append(line, server.Config.UserPassword(string(uuid))...)
		default:
			return nil, fmt.Errorf("未知节点协议：%s", server.Protocol)
		}
		line = append(line, `","speed_limit":`...)
		line = strconv.AppendInt(line, speed, 10)
		line = append(line, `,"device_limit":`...)
		line = strconv.AppendInt(line, device, 10)
		line = append(line, '}')
		buf.Write(line)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	buf.WriteByte(']')
	return NewPayload(bytes.Clone(buf.Bytes())), nil
}

type nodeBasic struct {
	PullInterval int32 `json:"pull_interval"`
	PushInterval int32 `json:"push_interval"`
	SpeedLimit   int32 `json:"speed_limit"`
}

type nodeRule struct {
	ID   int64  `json:"id"`
	Rule string `json:"rule"`
}

func (n *Nodes) Config(server *db.Server) (*Payload, error) {
	setting := n.settings.Get().Server
	basic := nodeBasic{PullInterval: setting.PullInterval, PushInterval: setting.PushInterval}
	if server.SpeedLimit != nil {
		basic.SpeedLimit = *server.SpeedLimit
	}
	return encodePayload(map[string]any{"basic": basic, "config": server.Config})
}

// AuditRules 返回该节点的拦截规则。
func (n *Nodes) AuditRules(ctx context.Context, server *db.Server) (*Payload, error) {
	rules, err := n.routes.matches(ctx, server, RouteBlock)
	if err != nil {
		return nil, err
	}
	return encodePayload(rules)
}

// WhiteList 返回不受拦截规则影响的地址，即该节点的直连规则。soga 的白名单不能匹配全部地址。
func (n *Nodes) WhiteList(ctx context.Context, server *db.Server) (*Payload, error) {
	rules, err := n.routes.matches(ctx, server, RouteDirect)
	if err != nil {
		return nil, err
	}
	list := []string{}
	for _, r := range rules {
		if r.Rule != matchAll {
			list = append(list, r.Rule)
		}
	}
	return encodePayload(list)
}

// ConfigFile 是 soga 从网址加载的配置文件。
type ConfigFile string

const (
	RoutesFile ConfigFile = "routes.toml"
	DNSFile    ConfigFile = "dns.yml"
)

// ConfigServer 返回配置令牌对应的节点。
func (n *Nodes) ConfigServer(ctx context.Context, token string) ([]db.Server, error) {
	if !configTokenPattern.MatchString(token) {
		return nil, errNodeRejected
	}
	server, err := n.store.ServerByConfigToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !server.Enabled) {
		return nil, errNodeRejected
	} else if err != nil {
		return nil, err
	}
	return []db.Server{server}, nil
}

// ConfigMachine 返回配置令牌对应的机器上启用的节点。
func (n *Nodes) ConfigMachine(ctx context.Context, token string) ([]db.Server, error) {
	if !configTokenPattern.MatchString(token) {
		return nil, errNodeRejected
	}
	machine, err := n.store.MachineByConfigToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !machine.Enabled) {
		return nil, errNodeRejected
	} else if err != nil {
		return nil, err
	}
	servers, err := n.store.MachineServers(ctx, &machine.ID)
	return enabledServers(servers), err
}

// ConfigBody 返回 servers 共用的配置文件。
func (n *Nodes) ConfigBody(ctx context.Context, servers []db.Server, file ConfigFile) (*Payload, error) {
	config, err := n.routes.config(ctx, servers)
	if err != nil {
		return nil, err
	}
	var body []byte
	switch file {
	case RoutesFile:
		body, err = config.routesTOML()
	case DNSFile:
		body, err = config.dnsYAML()
	}
	if err != nil {
		return nil, err
	}
	return NewPayload(body), nil
}

func encodePayload(v any) (*Payload, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return NewPayload(body), nil
}

// allowedUsers 返回 items 涉及的、属于 groupIDs 的用户。
// 写入前先用它过滤，否则节点可以通过上报其他用户的 ID 锁住他们的数据行。
func (n *Nodes) allowedUsers[T any](ctx context.Context, groupIDs []int64, items []T, id func(T) int64) (map[int64]bool, error) {
	all := make(map[int64]bool)
	for chunk := range slices.Chunk(items, batchSize) {
		ids := make([]int64, len(chunk))
		for i, item := range chunk {
			ids[i] = id(item)
		}
		allowed, err := n.groupUsers(ctx, groupIDs, ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(all, allowed)
	}
	return all, nil
}

// groupUsers 返回 ids 中套餐属于 groupIDs 的用户，节点不能上报其他用户的数据。
// 强制走主键：优化器选用套餐索引时会扫描整个套餐的用户。
func (n *Nodes) groupUsers(ctx context.Context, groupIDs, ids []int64) (map[int64]bool, error) {
	if len(groupIDs) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(groupIDs)+len(ids))
	for _, id := range groupIDs {
		args = append(args, id)
	}
	for _, id := range ids {
		args = append(args, id)
	}
	query := `SELECT id, plan_id IN (SELECT id FROM plan WHERE group_id IN (` + placeholders(len(groupIDs)) + `))
		FROM user FORCE INDEX (PRIMARY) WHERE id IN (` + placeholders(len(ids)) + `)`
	rows, err := n.store.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	allowed := make(map[int64]bool, len(ids))
	for rows.Next() {
		var id int64
		var ok sql.NullBool
		if err := rows.Scan(&id, &ok); err != nil {
			return nil, err
		}
		if ok.Bool {
			allowed[id] = true
		}
	}
	return allowed, rows.Err()
}

type AliveIP struct {
	ID  int64  `json:"id"`
	IPs IPList `json:"ips"`
}

// IPList 解码时跳过不正确的地址，并在达到上限后停止，避免超长列表占满内存。
type IPList []netip.Addr

const maxIPsPerUser = 256

func (l *IPList) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return err
	}
	for dec.More() && len(*l) < maxIPsPerUser {
		var s string
		if err := dec.Decode(&s); err != nil {
			return err
		}
		if ip, err := netip.ParseAddr(s); err == nil {
			*l = append(*l, ip.Unmap().WithZone(""))
		}
	}
	return nil
}

// SetAlive 记录在线 IP，忽略不属于该节点的用户。
func (n *Nodes) SetAlive(ctx context.Context, server *db.Server, items []AliveIP) error {
	groupIDs, err := n.groupIDs(ctx, server)
	if err != nil {
		return err
	}
	allowed, err := n.allowedUsers(ctx, groupIDs, items, func(item AliveIP) int64 { return item.ID })
	if err != nil {
		return err
	}
	alive := map[int64][]netip.Addr{}
	for _, item := range items {
		if allowed[item.ID] && len(item.IPs) > 0 {
			alive[item.ID] = item.IPs
		}
	}
	n.tracker.SetAlive(server.ID, alive)
	n.lastOnline.record(slices.Collect(maps.Keys(alive)), func(id int64) int64 { return id })
	return nil
}

type AuditEvent struct {
	UserID  int64 `json:"user_id"`
	AuditID int64 `json:"audit_id"`
}

// maxAuditEvents 限制单次上报写入的记录数，超出的丢弃：拒绝整批会使节点反复重发越来越大的内容。
const maxAuditEvents = 20_000

type auditEvents []AuditEvent

// accept 留下用户和规则都属于该节点的记录。
func (l auditEvents) accept(users map[int64]bool, rules []nodeRule) auditEvents {
	ids := map[int64]bool{}
	for _, r := range rules {
		ids[r.ID] = true
	}
	l = slices.DeleteFunc(l, func(e AuditEvent) bool { return !users[e.UserID] || !ids[e.AuditID] })
	return l[:min(len(l), maxAuditEvents)]
}

// AddAuditEvents 记录审计触发，忽略不属于该节点的用户和拦截规则。
func (n *Nodes) AddAuditEvents(ctx context.Context, server *db.Server, events []AuditEvent) error {
	slices.SortFunc(events, func(a, b AuditEvent) int {
		return cmp.Or(cmp.Compare(a.UserID, b.UserID), cmp.Compare(a.AuditID, b.AuditID))
	})
	events = slices.Compact(events)
	groupIDs, err := n.groupIDs(ctx, server)
	if err != nil {
		return err
	}
	allowed, err := n.allowedUsers(ctx, groupIDs, events, func(e AuditEvent) int64 { return e.UserID })
	if err != nil {
		return err
	}
	rules, err := n.routes.matches(ctx, server, RouteBlock)
	if err != nil {
		return err
	}
	events = auditEvents(events).accept(allowed, rules)
	if len(events) == 0 {
		return nil
	}
	date, now := today(), time.Now().UTC().Truncate(time.Second)
	groups := make([]any, len(groupIDs))
	for i, id := range groupIDs {
		groups[i] = id
	}
	// INSERT … SELECT 在默认隔离级别下会给读到的用户和套餐加锁，先用户后套餐，与下单的顺序相反
	return n.store.TxReadCommitted(ctx, func(tx *sql.Tx, q *db.Queries) error {
		// 外键检查会锁定节点，先锁定它，与上报流量的加锁顺序一致
		if _, err := q.ShareServer(ctx, server.ID); errors.Is(err, sql.ErrNoRows) {
			return nil
		} else if err != nil {
			return err
		}
		for chunk := range slices.Chunk(events, batchSize) {
			b := newBatch(len(chunk), 2)
			for _, e := range chunk {
				b.add(e.UserID, e.AuditID)
			}
			args := append([]any{server.ID, date, now}, b.args...)
			_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (user_id, server_id, rule_id, date, last_at)
				SELECT user.id, ?, audit_rule.id, ?, ?
				FROM (VALUES `+b.rows()+`) AS t (user_id, rule_id)
				JOIN user ON user.id = t.user_id
				JOIN audit_rule ON audit_rule.id = t.rule_id
				WHERE user.plan_id IN (SELECT id FROM plan WHERE group_id IN (`+placeholders(len(groups))+`))
				ON DUPLICATE KEY UPDATE count = audit_log.count + 1, last_at = VALUES(last_at)`, append(args, groups...)...)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func placeholders(n int) string { return strings.Repeat("?,", n-1) + "?" }

// today 是统计所用的日期，以服务器所在时区划分。
func today() string { return time.Now().Format(time.DateOnly) }
