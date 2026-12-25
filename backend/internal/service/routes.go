package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Routes 管理路由规则与代理出口，并生成节点使用的规则和配置文件。
type Routes struct {
	store *store.Store
}

func NewRoutes(s *store.Store) *Routes { return &Routes{store: s} }

type RouteAction string

const (
	// RouteBlock 禁止访问并记录审计日志
	RouteBlock RouteAction = "block"
	// RouteDirect 不经过审计和代理出口，直接连接
	RouteDirect RouteAction = "direct"
	// RouteDNS 用指定的 DNS 解析
	RouteDNS RouteAction = "dns"
	// RouteProxy 经代理出口连接
	RouteProxy RouteAction = "proxy"
)

// matchAll 匹配全部目标地址，只用于 direct 和 proxy。
const matchAll = "*"

type RouteRuleInput struct {
	Name   string      `json:"name"`
	Action RouteAction `json:"action"`
	// Matches 是 soga 格式的匹配规则，满足任意一条即可
	Matches []string `json:"matches"`
	// AllServers 为 false 时只作用于 ServerIDs，指定的节点全部删除后不作用于任何节点
	AllServers bool    `json:"all_servers"`
	ServerIDs  []int64 `json:"server_ids"`
	// DNS 是逗号分隔的 DNS 地址，只用于 dns
	DNS string `json:"dns"`
	// OutboundID 是代理出口，只用于 proxy
	OutboundID *int64 `json:"outbound_id"`
}

const (
	maxRouteMatches = 1000
	maxDNSLength    = 512
)

func (in *RouteRuleInput) normalize() (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	dns, outboundID := in.DNS, in.OutboundID
	in.DNS, in.OutboundID = "", nil
	switch in.Action {
	case RouteBlock, RouteDirect:
	case RouteDNS:
		if in.DNS, err = normalizeDNS(dns); err != nil {
			return err
		}
	case RouteProxy:
		if in.OutboundID = outboundID; outboundID == nil {
			return httpx.Invalid("请选择出站")
		}
	default:
		return httpx.Invalid("动作不正确")
	}
	if err := in.normalizeMatches(); err != nil {
		return err
	}
	if in.AllServers {
		in.ServerIDs = nil
		return nil
	}
	in.ServerIDs = slices.Compact(slices.Sorted(slices.Values(in.ServerIDs)))
	if len(in.ServerIDs) == 0 {
		return httpx.Invalid("请选择节点")
	}
	if len(in.ServerIDs) > maxServerBatch {
		return httpx.Invalidf("每次最多操作 %d 个节点", maxServerBatch)
	}
	return nil
}

func (in *RouteRuleInput) normalizeMatches() error {
	if len(in.Matches) == 0 {
		return httpx.Invalid("请填写匹配规则")
	}
	if len(in.Matches) > maxRouteMatches {
		return httpx.Invalidf("匹配规则最多 %d 条", maxRouteMatches)
	}
	for i, match := range in.Matches {
		match, err := node.NormalizeRule(match)
		if err != nil {
			return err
		}
		in.Matches[i] = match
		switch in.Action {
		case RouteDirect, RouteProxy:
		case RouteDNS:
			if match == matchAll || !node.MatchesDomain(match) {
				return httpx.Invalidf("DNS 规则只能匹配域名：%s", match)
			}
		case RouteBlock:
			if match == matchAll {
				return httpx.Invalid("拦截规则不能匹配全部地址")
			}
		}
	}
	return nil
}

// normalizeDNS 校验逗号分隔的 DNS 地址：主机、主机:端口，或 tcp://、tcp-tls://、https:// 网址。
func normalizeDNS(s string) (string, error) {
	var out []string
	for address := range strings.SplitSeq(s, ",") {
		if address = strings.TrimSpace(address); address == "" {
			continue
		}
		if !validDNS(address) {
			return "", httpx.Invalidf("DNS 地址不正确：%s", address)
		}
		out = append(out, address)
	}
	joined := strings.Join(out, ",")
	if joined == "" || len(joined) > maxDNSLength {
		return "", httpx.Invalidf("请填写 DNS 地址，总长度不能超过 %d 个字符", maxDNSLength)
	}
	return joined, nil
}

func validDNS(address string) bool {
	scheme, host, ok := strings.Cut(address, "://")
	if !ok {
		host = address
	} else if scheme == "https" {
		u, err := url.Parse(address)
		return err == nil && u.User == nil && u.RawQuery == "" && u.Fragment == "" && validHostPort(u.Host) &&
			outboundPathPattern.MatchString(u.EscapedPath()) && u.String() == address
	} else if scheme != "tcp" && scheme != "tcp-tls" {
		return false
	}
	return validHostPort(host)
}

// validHostPort 接受主机或主机:端口，带端口的 IPv6 需要方括号。
func validHostPort(s string) bool {
	if node.ValidHost(s) {
		return true
	}
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		host = strings.TrimSuffix(strings.TrimPrefix(s, "["), "]")
		_, err := netip.ParseAddr(host)
		return err == nil && s == "["+host+"]"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	return err == nil && n > 0 && node.ValidHost(host)
}

func (r *Routes) CreateRule(ctx context.Context, in RouteRuleInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	err = r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		if _, err := q.LockRouteRules(ctx); err != nil {
			return err
		}
		id, err = q.CreateRouteRule(ctx, db.CreateRouteRuleParams{
			Name: in.Name, Action: string(in.Action), Matches: billing.Tags(in.Matches), AllServers: in.AllServers,
			Dns: in.DNS, OutboundID: in.OutboundID,
		})
		if err != nil {
			return err
		}
		return in.addServers(ctx, q, id)
	})
	return id, translate(err)
}

func (r *Routes) UpdateRule(ctx context.Context, id int64, in RouteRuleInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return translate(r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := in.lockServers(ctx, q); err != nil {
			return err
		}
		if _, err := q.LockRouteRule(ctx, id); err != nil {
			return notFound(err)
		}
		err := q.UpdateRouteRule(ctx, db.UpdateRouteRuleParams{
			Name: in.Name, Action: string(in.Action), Matches: billing.Tags(in.Matches), AllServers: in.AllServers,
			Dns: in.DNS, OutboundID: in.OutboundID, ID: id,
		})
		if err != nil {
			return err
		}
		if err := q.ClearRouteRuleServers(ctx, id); err != nil {
			return err
		}
		return in.addServers(ctx, q, id)
	}))
}

// lockServers 锁定指定的节点。先锁节点再锁规则，与删除节点、写入审计日志的顺序一致。
func (in *RouteRuleInput) lockServers(ctx context.Context, q *db.Queries) error {
	if len(in.ServerIDs) == 0 {
		return nil
	}
	ids, err := q.ShareParentServers(ctx, in.ServerIDs)
	if err == nil && len(ids) != len(in.ServerIDs) {
		err = errServersChanged
	}
	return err
}

func (in *RouteRuleInput) addServers(ctx context.Context, q *db.Queries, id int64) error {
	for _, serverID := range in.ServerIDs {
		if err := q.AddRouteRuleServer(ctx, db.AddRouteRuleServerParams{RuleID: id, ServerID: serverID}); err != nil {
			return err
		}
	}
	return nil
}

func (r *Routes) DeleteRule(ctx context.Context, id int64) error {
	return affected(r.store.DeleteRouteRule(ctx, id))
}

// SortRules 按 ids 的顺序排列规则，ids 必须包含全部规则。
func (r *Routes) SortRules(ctx context.Context, ids []int64) error {
	return r.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockRouteRules(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("规则列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdateRouteRuleSort(ctx, db.UpdateRouteRuleSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

// RouteRule 是一条路由规则，ServerIDs 只在 AllServers 为 false 时有内容。
type RouteRule struct {
	ID int64 `json:"id"`
	RouteRuleInput
}

func (r *RouteRule) appliesTo(s *db.Server) bool {
	return r.AllServers || slices.Contains(r.ServerIDs, s.ID)
}

// split 把节点分成规则作用的和不作用的两部分。
func (r *RouteRule) split(servers []db.Server) (inside, outside []db.Server) {
	for _, s := range servers {
		if r.appliesTo(&s) {
			inside = append(inside, s)
		} else {
			outside = append(outside, s)
		}
	}
	return inside, outside
}

// Rules 按顺序返回全部规则。
func (r *Routes) Rules(ctx context.Context) ([]RouteRule, error) {
	rows, err := r.store.ListRouteRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RouteRule, len(rows))
	for i, row := range rows {
		rule := row.AuditRule
		out[i] = RouteRule{ID: rule.ID, RouteRuleInput: RouteRuleInput{
			Name: rule.Name, Action: RouteAction(rule.Action), Matches: rule.Matches, AllServers: rule.AllServers,
			DNS: rule.Dns, OutboundID: rule.OutboundID,
		}}
		if err := json.Unmarshal(row.ServerIds, &out[i].ServerIDs); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// matches 返回作用于该节点的指定动作的规则，每个匹配条件一项。
func (r *Routes) matches(ctx context.Context, server *db.Server, action RouteAction) ([]nodeRule, error) {
	rules, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	out := []nodeRule{}
	for _, rule := range rules {
		if rule.Action != action || !rule.appliesTo(server) {
			continue
		}
		for _, match := range rule.Matches {
			out = append(out, nodeRule{ID: rule.ID, Rule: match})
		}
	}
	return out, nil
}

// sogaConfig 是一个 soga 进程的路由与 DNS 配置。进程可以对接多个节点，而配置由它们共用。
type sogaConfig struct {
	routes []sogaRoute
	dns    []dnsServer
	// skipped 是无法在该进程上表达、因而没有生效的规则名称
	skipped []string
}

type sogaRoute struct {
	Rules []string  `toml:"rules"`
	Outs  []sogaOut `toml:"outs"`
}

// sogaOut 的 OutboundSettings 在直连时为 nil。
type sogaOut struct {
	Type string `toml:"type"`
	*OutboundSettings
}

type dnsServer struct {
	addresses string
	rules     []string
}

// config 生成 servers 所在进程的配置，servers 不包含子节点。
func (r *Routes) config(ctx context.Context, servers []db.Server) (*sogaConfig, error) {
	rules, err := r.Rules(ctx)
	if err != nil {
		return nil, err
	}
	outbounds, err := r.Outbounds(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Outbound, len(outbounds))
	for i := range outbounds {
		byID[outbounds[i].ID] = &outbounds[i]
	}
	return newSogaConfig(servers, rules, byID), nil
}

func newSogaConfig(servers []db.Server, rules []RouteRule, outbounds map[int64]*Outbound) *sogaConfig {
	c := &sogaConfig{}
	// rest 是还没有被前面的路由完全接管的节点
	rest := servers
	for i, rule := range rules {
		switch rule.Action {
		case RouteBlock:
		case RouteDNS:
			c.addDNS(servers, &rule)
		case RouteDirect:
			rest = c.addRoute(rest, &rule, rules[i+1:], sogaOut{Type: "direct"})
		case RouteProxy:
			// 出站在规则之后读取，其间规则和出站可能都已被删除
			if out := outbounds[*rule.OutboundID]; out != nil {
				rest = c.addRoute(rest, &rule, rules[i+1:], sogaOut{string(out.Type), &out.Settings})
			}
		}
	}
	// 没有匹配任何路由的连接会被 soga 关闭
	c.route([]string{matchAll}, sogaOut{Type: "direct"})
	return c
}

func (c *sogaConfig) route(rules []string, out sogaOut) {
	c.routes = append(c.routes, sogaRoute{Rules: rules, Outs: []sogaOut{out}})
}

// addRoute 加入一条规则的路由，later 是它之后的规则，返回仍需要后续路由的节点。
//
// soga 的一条路由不能同时限定节点和目标地址，规则只作用于部分节点时：匹配全部地址的，按节点 ID 分流；
// 其余节点之后都不再用到代理的，它们本来就全部直连，先按节点 ID 直连即可；除此之外无法表达，跳过这条规则。
func (c *sogaConfig) addRoute(rest []db.Server, rule *RouteRule, later []RouteRule, out sogaOut) []db.Server {
	inside, outside := rule.split(rest)
	if len(inside) == 0 {
		return rest
	}
	all := slices.Contains(rule.Matches, matchAll)
	if len(outside) == 0 {
		c.route(rule.Matches, out)
		if all {
			return nil
		}
		return rest
	}
	if all {
		c.route(nodeIDRule(inside), out)
		return outside
	}
	usesProxy := func(s db.Server) bool {
		return slices.ContainsFunc(later, func(r RouteRule) bool { return r.Action == RouteProxy && r.appliesTo(&s) })
	}
	if slices.ContainsFunc(outside, usesProxy) {
		c.skipped = append(c.skipped, rule.Name)
		return rest
	}
	c.route(nodeIDRule(outside), sogaOut{Type: "direct"})
	c.route(rule.Matches, out)
	return inside
}

func nodeIDRule(servers []db.Server) []string {
	ids := make([]string, len(servers))
	for i, s := range servers {
		ids[i] = strconv.Itoa(int(*s.NodeID))
	}
	return []string{"node_id:" + strings.Join(ids, ",")}
}

// addDNS 合并 DNS 地址相同的规则。DNS 规则不能限定节点，只作用于部分节点时跳过。
func (c *sogaConfig) addDNS(servers []db.Server, rule *RouteRule) {
	inside, outside := rule.split(servers)
	switch {
	case len(inside) == 0:
		return
	case len(outside) > 0:
		c.skipped = append(c.skipped, rule.Name)
		return
	}
	for i := range c.dns {
		if c.dns[i].addresses == rule.DNS {
			c.dns[i].rules = append(c.dns[i].rules, rule.Matches...)
			return
		}
	}
	c.dns = append(c.dns, dnsServer{rule.DNS, slices.Clone(rule.Matches)})
}

func (c *sogaConfig) routesTOML() ([]byte, error) {
	return toml.Marshal(struct {
		Enable bool        `toml:"enable"`
		Routes []sogaRoute `toml:"routes"`
	}{true, c.routes})
}

// dnsYAML 每行一个 DNS，键和值都写成 JSON：它是 YAML 的子集，不同解析器得到的内容一致。
func (c *sogaConfig) dnsYAML() ([]byte, error) {
	if len(c.dns) == 0 {
		return []byte("{}\n"), nil
	}
	var out []byte
	for _, server := range c.dns {
		key, err := json.Marshal(server.addresses)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(map[string]any{"strategy": "ipv4_first", "rules": server.rules})
		if err != nil {
			return nil, err
		}
		out = append(append(append(append(out, key...), ": "...), value...), '\n')
	}
	return out, nil
}
