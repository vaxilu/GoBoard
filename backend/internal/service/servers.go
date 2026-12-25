package service

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type ServerInput struct {
	// NodeID 是 soga 使用的节点 ID，新建时为 nil 则自动分配
	NodeID *int32 `json:"node_id"`
	// ParentID 不为 nil 时是子节点，只采用展示和客户端侧的字段，其余沿用父节点
	ParentID *int64 `json:"parent_id"`
	// MachineID 是所属的机器，子节点没有
	MachineID   *int64          `json:"machine_id"`
	Name        string          `json:"name"`
	Protocol    node.Protocol   `json:"protocol"`
	Host        string          `json:"host"`
	Port        int32           `json:"port"`
	RatePercent int32           `json:"rate_percent"`
	RateRanges  node.RateRanges `json:"rate_ranges"`
	SpeedLimit  *int32          `json:"speed_limit"`
	Visible     bool            `json:"visible"`
	Enabled     bool            `json:"enabled"`
	Tags        billing.Tags    `json:"tags"`
	GroupIDs    []int64         `json:"group_ids"`
	// TrafficLimit 按实际流量计，nil 表示不限
	TrafficLimit *int64 `json:"traffic_limit"`
	// StopOnLimit 表示流量用尽后停止服务，否则只从订阅中隐藏
	StopOnLimit bool `json:"stop_on_limit"`
	// TrafficResetDay 是每月重置日，当月没有这一天时取最后一天，nil 表示不自动重置
	TrafficResetDay *int32      `json:"traffic_reset_day"`
	Config          node.Config `json:"config"`
	Client          node.Client `json:"client"`
}

// reservedNames 是 Clash 配置中已被占用的名称，节点不能重名。
var reservedNames = []string{"DIRECT", "REJECT", "REJECT-DROP", "PASS", "COMPATIBLE", "GLOBAL", node.ProxyGroupName}

func (in *ServerInput) normalize() (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	if slices.Contains(reservedNames, in.Name) {
		return httpx.Invalid("该名称不可用作节点名称")
	}
	if !node.ValidHost(in.Host) {
		return httpx.Invalid("连接地址应为域名或 IP")
	}
	if in.Port < 1 || in.Port > 65535 {
		return httpx.Invalid("连接端口应在 1 到 65535 之间")
	}
	slices.Sort(in.GroupIDs)
	in.GroupIDs = slices.Compact(in.GroupIDs)
	if err := normalizeTags(in.Tags); err != nil {
		return err
	}
	if in.ParentID != nil {
		return nil
	}
	if in.NodeID != nil && *in.NodeID < 1 {
		return httpx.Invalid("节点 ID 应为正整数")
	}
	if err := validRate(in.RatePercent); err != nil {
		return err
	}
	if in.RateRanges, err = in.RateRanges.Normalize(); err != nil {
		return err
	}
	if in.SpeedLimit != nil && (*in.SpeedLimit < 1 || *in.SpeedLimit > 1_000_000) {
		return httpx.Invalid("节点限速应在 1 到 1000000 Mbps 之间")
	}
	if in.TrafficLimit != nil && *in.TrafficLimit < 1 {
		return httpx.Invalid("节点流量限额应大于 0，留空表示不限")
	}
	if in.TrafficLimit != nil && *in.TrafficLimit > maxTotal {
		return httpx.Invalid("节点流量限额过大")
	}
	if in.TrafficResetDay != nil && (*in.TrafficResetDay < 1 || *in.TrafficResetDay > 31) {
		return httpx.Invalid("每月流量重置日应在 1 到 31 之间")
	}
	in.Config, in.Client, err = in.Config.Normalize(in.Protocol, in.Client)
	return err
}

func validRate(percent int32) error {
	if percent < 0 || percent > node.MaxRatePercent {
		return httpx.Invalid("倍率应在 0 到 1000 倍之间")
	}
	return nil
}

// apply 把输入写入 row。parent 是已锁定的父节点，不是子节点时为 nil。
func (in *ServerInput) apply(row *db.Server, parent *db.Server) error {
	row.ParentID, row.Name, row.Host, row.Port = in.ParentID, in.Name, in.Host, in.Port
	row.Visible, row.Enabled, row.Tags = in.Visible, in.Enabled, in.Tags
	if parent != nil {
		if err := in.Client.ValidateChild(parent.Protocol, parent.Config, parent.Client); err != nil {
			return err
		}
		row.NodeID, row.MachineID = nil, nil
		row.Protocol, row.Config, row.Client = parent.Protocol, node.Config{}, in.Client
		row.RatePercent, row.RateRanges, row.SpeedLimit = 100, node.RateRanges{}, nil
		row.TrafficLimit, row.StopOnLimit, row.TrafficResetDay, row.TrafficResetAt = nil, false, nil, nil
		return nil
	}
	if in.NodeID != nil {
		row.NodeID = in.NodeID
	}
	row.MachineID = in.MachineID
	row.Protocol, row.Config, row.Client = in.Protocol, in.Config, in.Client
	row.RatePercent, row.RateRanges, row.SpeedLimit = in.RatePercent, in.RateRanges, in.SpeedLimit
	row.TrafficLimit, row.StopOnLimit = in.TrafficLimit, in.StopOnLimit
	switch {
	case in.TrafficResetDay == nil:
		row.TrafficResetAt = nil
	case row.TrafficResetDay == nil || *row.TrafficResetDay != *in.TrafficResetDay:
		row.TrafficResetAt = nextServerReset(time.Now(), *in.TrafficResetDay)
	}
	row.TrafficResetDay = in.TrafficResetDay
	return nil
}

func nextServerReset(now time.Time, day int32) *time.Time {
	next := nextMonthDay(now, int(day)).UTC()
	return &next
}

// CreateServer 新建节点并排在最后。
func (c *Catalog) CreateServer(ctx context.Context, operator Actor, in ServerInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	err = c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := q.LockServerCreation(ctx); err != nil {
			return err
		}
		_, parent, err := lockFamily(ctx, q, 0, in.ParentID)
		if err != nil {
			return err
		}
		var row db.Server
		if err := in.apply(&row, parent); err != nil {
			return err
		}
		if id, err = insertServer(ctx, q, &row, in.GroupIDs); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
	return id, translate(err)
}

// insertServer 写入新节点，补上排序、密钥和未指定的节点 ID。事务需要先调用 LockServerCreation。
func insertServer(ctx context.Context, q *db.Queries, row *db.Server, groupIDs []int64) (int64, error) {
	next, err := q.NextServer(ctx)
	if err != nil {
		return 0, err
	}
	if row.NodeID == nil && row.ParentID == nil {
		if next.NodeID > math.MaxInt32 {
			return 0, httpx.Invalid("无法自动分配节点 ID，请手动填写")
		}
		nodeID := int32(next.NodeID)
		row.NodeID = &nodeID
	}
	id, err := q.CreateServer(ctx, db.CreateServerParams{
		NodeID: row.NodeID, ParentID: row.ParentID, Name: row.Name, Protocol: row.Protocol, Host: row.Host, Port: row.Port,
		RatePercent: row.RatePercent, RateRanges: row.RateRanges, SpeedLimit: row.SpeedLimit, Sort: int32(next.Sort),
		Visible: row.Visible, Enabled: row.Enabled, Tags: row.Tags, TrafficLimit: row.TrafficLimit, StopOnLimit: row.StopOnLimit,
		TrafficResetDay: row.TrafficResetDay, TrafficResetAt: row.TrafficResetAt, ApiKey: newAPIKey(), Config: row.Config,
		Client: row.Client, MachineID: row.MachineID, ConfigToken: newConfigToken(),
	})
	if err != nil {
		return 0, err
	}
	return id, addServerGroups(ctx, q, id, groupIDs)
}

// lockFamily 按 ID 顺序锁定节点与它的父节点，并确认层级只有一层。新建时 id 为 0，此时 row 为 nil。
func lockFamily(ctx context.Context, q *db.Queries, id int64, parentID *int64) (row, parent *db.Server, err error) {
	var ids []int64
	if id != 0 {
		ids = append(ids, id)
	}
	if parentID != nil {
		ids = append(ids, *parentID)
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}
	rows, err := q.LockServers(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	for i := range rows {
		if rows[i].ID == id {
			row = &rows[i]
		} else {
			parent = &rows[i]
		}
	}
	if id != 0 && row == nil {
		return nil, nil, httpx.ErrNotFound
	}
	if parentID == nil {
		return row, nil, nil
	}
	if parent == nil || parent.ParentID != nil {
		return nil, nil, httpx.Invalid("父节点不存在，或它本身是子节点")
	}
	if row != nil {
		if has, err := q.HasChildServers(ctx, &id); err != nil || has {
			if err == nil {
				err = httpx.Conflict("该节点有子节点，不能再设为其他节点的子节点")
			}
			return nil, nil, err
		}
	}
	return row, parent, nil
}

func (c *Catalog) UpdateServer(ctx context.Context, id int64, in ServerInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	err := c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		row, parent, err := lockFamily(ctx, q, id, in.ParentID)
		if err != nil {
			return err
		}
		if err := in.apply(row, parent); err != nil {
			return err
		}
		if row.NodeID == nil && row.ParentID == nil {
			return httpx.Invalid("请填写节点 ID")
		}
		// 新建和修改子节点时也会锁定父节点，因此加锁后读到的子节点是完整的
		if row.ParentID == nil && row.Config.BreaksEntryTLS(row.Protocol) {
			names, err := q.EntryTLSChildNames(ctx, &id)
			if err != nil {
				return err
			}
			if len(names) > 0 {
				return httpx.Invalidf("以下子节点使用了入口 TLS，与新的协议配置不兼容，请先在子节点中取消：%s", strings.Join(names, ", "))
			}
		}
		// 子节点不单独对接，不能是路由规则的目标
		if row.ParentID != nil {
			if err := q.ClearServerRouteRules(ctx, id); err != nil {
				return err
			}
		}
		return updateServer(ctx, q, row, in.GroupIDs)
	})
	if err != nil {
		return translate(err)
	}
	if in.ParentID != nil {
		c.tracker.Forget(id)
	}
	return nil
}

func updateServer(ctx context.Context, q *db.Queries, row *db.Server, groupIDs []int64) error {
	err := q.UpdateServer(ctx, db.UpdateServerParams{
		NodeID: row.NodeID, ParentID: row.ParentID, Name: row.Name, Protocol: row.Protocol, Host: row.Host, Port: row.Port,
		RatePercent: row.RatePercent, RateRanges: row.RateRanges, SpeedLimit: row.SpeedLimit, Visible: row.Visible,
		Enabled: row.Enabled, Tags: row.Tags, TrafficLimit: row.TrafficLimit, StopOnLimit: row.StopOnLimit,
		TrafficResetDay: row.TrafficResetDay, TrafficResetAt: row.TrafficResetAt, Config: row.Config, Client: row.Client,
		MachineID: row.MachineID, ID: row.ID,
	})
	if err != nil {
		return err
	}
	if err := q.ClearServerGroups(ctx, []int64{row.ID}); err != nil {
		return err
	}
	return addServerGroups(ctx, q, row.ID, groupIDs)
}

func addServerGroups(ctx context.Context, q *db.Queries, serverID int64, groupIDs []int64) error {
	for _, groupID := range groupIDs {
		if err := q.AddServerGroup(ctx, db.AddServerGroupParams{ServerID: serverID, GroupID: groupID}); err != nil {
			return err
		}
	}
	return nil
}

// CopyServer 复制节点：名称避开已有的，更换全部密钥，流量从零开始，默认隐藏。
func (c *Catalog) CopyServer(ctx context.Context, operator Actor, id int64) (copied int64, err error) {
	err = c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := q.LockServerCreation(ctx); err != nil {
			return err
		}
		source, err := q.ServerByID(ctx, id)
		if err != nil {
			return notFound(err)
		}
		// 复制子节点时，父节点不能同时改成不兼容的配置
		row, _, err := lockFamily(ctx, q, id, source.ParentID)
		if err != nil {
			return err
		}
		if !equalPtr(row.ParentID, source.ParentID) {
			return store.ErrRetry
		}
		groupIDs, err := q.ServerGroupIDs(ctx, id)
		if err != nil {
			return err
		}
		names, err := q.ServerNames(ctx)
		if err != nil {
			return err
		}
		row.Name = copyName(row.Name, names)
		// 同一台机器的节点共用路由配置，副本留在机器上会使部分规则不再生效
		row.NodeID, row.MachineID, row.Visible = nil, nil, false
		if row.ParentID == nil {
			if row.Config, row.Client, err = row.Config.Regenerate(row.Protocol, row.Client); err != nil {
				return err
			}
		}
		if row.TrafficResetDay != nil {
			row.TrafficResetAt = nextServerReset(time.Now(), *row.TrafficResetDay)
		}
		if copied, err = insertServer(ctx, q, row, groupIDs); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
	return copied, translate(err)
}

// copyName 返回不与 existing 重复的名称，必要时截短原名称。名称的唯一约束不区分大小写。
func copyName(name string, existing []string) string {
	for i := 1; ; i++ {
		suffix := " 副本"
		if i > 1 {
			suffix = fmt.Sprintf(" 副本 %d", i)
		}
		base := []rune(name)
		candidate := string(base[:min(len(base), 64-utf8.RuneCountInString(suffix))]) + suffix
		if !slices.ContainsFunc(existing, func(s string) bool { return strings.EqualFold(s, candidate) }) {
			return candidate
		}
	}
}

// SortServers 按 ids 的顺序排列节点，ids 必须包含全部节点。
func (c *Catalog) SortServers(ctx context.Context, ids []int64) error {
	return c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockServerIDs(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return errServersChanged
		}
		for i, id := range ids {
			if err := q.UpdateServerSort(ctx, db.UpdateServerSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

var errServersChanged = httpx.Conflict("节点列表已变化，请刷新后重试")

// ServerBatch 是一组节点的 ID。
type ServerBatch struct {
	IDs []int64 `json:"ids"`
}

const maxServerBatch = 1000

// ServerPatch 是批量修改的内容，nil 表示保持不变。
type ServerPatch struct {
	ServerBatch
	Visible *bool `json:"visible"`
	Enabled *bool `json:"enabled"`
	// RatePercent 只修改基础倍率，子节点使用父节点的倍率，不受影响
	RatePercent *int32        `json:"rate_percent"`
	Tags        *billing.Tags `json:"tags"`
	GroupIDs    *[]int64      `json:"group_ids"`
}

// lock 锁定全部节点，有节点已被删除时返回错误。
func (b ServerBatch) lock(ctx context.Context, q *db.Queries) ([]db.Server, error) {
	ids := slices.Compact(slices.Sorted(slices.Values(b.IDs)))
	if len(ids) == 0 {
		return nil, httpx.Invalid("请选择节点")
	}
	if len(b.IDs) > maxServerBatch {
		return nil, httpx.Invalidf("每次最多操作 %d 个节点", maxServerBatch)
	}
	rows, err := q.LockServers(ctx, ids)
	if err == nil && len(rows) != len(ids) {
		err = errServersChanged
	}
	return rows, err
}

func (c *Catalog) BatchUpdateServers(ctx context.Context, p ServerPatch) error {
	if p.Visible == nil && p.Enabled == nil && p.RatePercent == nil && p.Tags == nil && p.GroupIDs == nil {
		return httpx.Invalid("请选择要修改的内容")
	}
	if p.RatePercent != nil {
		if err := validRate(*p.RatePercent); err != nil {
			return err
		}
	}
	if p.Tags != nil {
		if err := normalizeTags(*p.Tags); err != nil {
			return err
		}
	}
	return translate(c.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		if _, err := p.lock(ctx, q); err != nil {
			return err
		}
		if set, args := p.assignments(); len(set) > 0 {
			for _, id := range p.IDs {
				args = append(args, id)
			}
			query := "UPDATE server SET " + strings.Join(set, ", ") + " WHERE id IN (?" + strings.Repeat(", ?", len(p.IDs)-1) + ")"
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return err
			}
		}
		if p.GroupIDs == nil {
			return nil
		}
		if err := q.ClearServerGroups(ctx, p.IDs); err != nil {
			return err
		}
		for _, groupID := range slices.Compact(slices.Sorted(slices.Values(*p.GroupIDs))) {
			if err := q.AddServersToGroup(ctx, db.AddServersToGroupParams{GroupID: groupID, ServerIds: p.IDs}); err != nil {
				return err
			}
		}
		return nil
	}))
}

// assignments 返回 server 表中需要修改的列及其值。
func (p ServerPatch) assignments() (set []string, args []any) {
	if p.Visible != nil {
		set, args = append(set, "visible = ?"), append(args, *p.Visible)
	}
	if p.Enabled != nil {
		set, args = append(set, "enabled = ?"), append(args, *p.Enabled)
	}
	if p.RatePercent != nil {
		set, args = append(set, "rate_percent = ?"), append(args, *p.RatePercent)
	}
	if p.Tags != nil {
		set, args = append(set, "tags = ?"), append(args, *p.Tags)
	}
	return set, args
}

// DeleteServers 删除节点。父节点的子节点必须一并选中，否则拒绝。
func (c *Catalog) DeleteServers(ctx context.Context, b ServerBatch) error {
	err := c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := b.lock(ctx, q); err != nil {
			return err
		}
		if err := q.DeleteChildServers(ctx, b.IDs); err != nil {
			return err
		}
		err := q.DeleteServers(ctx, b.IDs)
		if store.IsReferenced(err) {
			return httpx.Conflict("请先删除它的子节点")
		}
		return err
	})
	if err != nil {
		return err
	}
	for _, id := range b.IDs {
		c.tracker.Forget(id)
	}
	return nil
}

// ClearServersTraffic 清零节点的累计流量，不影响用户用量和每日统计。
func (c *Catalog) ClearServersTraffic(ctx context.Context, b ServerBatch) error {
	return c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := b.lock(ctx, q); err != nil {
			return err
		}
		return q.ClearServersUsage(ctx, b.IDs)
	})
}

// ResetDueServers 清零到达重置日的节点流量，并安排下一次重置。
func (c *Catalog) ResetDueServers(ctx context.Context, now time.Time) error {
	at := now.UTC().Truncate(time.Second)
	due, err := c.store.ServersDueReset(ctx, &at)
	if err != nil {
		return err
	}
	for _, s := range due {
		err := c.store.ResetServerUsage(ctx, db.ResetServerUsageParams{
			Next: nextServerReset(now, *s.TrafficResetDay), ID: s.ID, Day: s.TrafficResetDay, Now: &at,
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *Catalog) ResetServerKey(ctx context.Context, operator Actor, id int64) (string, error) {
	key := newAPIKey()
	return key, c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := affected(q.UpdateServerKey(ctx, db.UpdateServerKeyParams{ApiKey: key, ID: id})); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
}

func (c *Catalog) ResetServerConfigToken(ctx context.Context, operator Actor, id int64) (string, error) {
	token := newConfigToken()
	return token, c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := affected(q.UpdateServerConfigToken(ctx, db.UpdateServerConfigTokenParams{ConfigToken: token, ID: id})); err != nil {
			return err
		}
		return operator.confirm(ctx, q)
	})
}

// ServiceID 返回实际对接 soga 的节点：子节点为它的父节点。
func ServiceID(s *db.Server) int64 {
	if s.ParentID != nil {
		return *s.ParentID
	}
	return s.ID
}

// serverList 是从数据库读取的节点。
type serverList []db.Server

// inherit 为其中的子节点填入父节点的协议、倍率和限速，以及客户端在子节点的入口处看到的配置。
func (l serverList) inherit(ctx context.Context, q *db.Queries) error {
	parents := map[int64]*db.Server{}
	for _, s := range l {
		if s.ParentID != nil {
			parents[*s.ParentID] = nil
		}
	}
	if len(parents) == 0 {
		return nil
	}
	rows, err := q.ServersByIDs(ctx, slices.Collect(maps.Keys(parents)))
	if err != nil {
		return err
	}
	for i := range rows {
		parents[rows[i].ID] = &rows[i]
	}
	for i := range l {
		s := &l[i]
		if s.ParentID == nil {
			continue
		}
		p := parents[*s.ParentID]
		if p == nil {
			return fmt.Errorf("节点 %d 的父节点不存在", s.ID)
		}
		s.Protocol = p.Protocol
		s.Config, s.Client = s.Client.Inherit(p.Protocol, p.Config, p.Client)
		s.RatePercent, s.RateRanges, s.SpeedLimit = p.RatePercent, p.RateRanges, p.SpeedLimit
	}
	return nil
}

// Server 是节点及其所属权限组。子节点的协议、倍率等字段来自父节点。
type Server struct {
	db.Server
	GroupIDs []int64
}

func (c *Catalog) Servers(ctx context.Context) ([]Server, error) {
	rows, err := c.store.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	if err := serverList(rows).inherit(ctx, c.store.Queries); err != nil {
		return nil, err
	}
	members, err := c.store.ListServerGroups(ctx)
	if err != nil {
		return nil, err
	}
	groups := make(map[int64][]int64, len(rows))
	for _, m := range members {
		groups[m.ServerID] = append(groups[m.ServerID], m.GroupID)
	}
	servers := make([]Server, len(rows))
	for i, row := range rows {
		servers[i] = Server{Server: row, GroupIDs: groups[row.ID]}
	}
	return servers, nil
}

// Server 返回单个节点。子节点的配置是父节点的原样，客户端参数是它自己设置的内容，两者没有合并。
func (c *Catalog) Server(ctx context.Context, id int64) (*Server, error) {
	row, err := c.store.ServerByID(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	rows := serverList{row}
	if err := rows.inherit(ctx, c.store.Queries); err != nil {
		return nil, err
	}
	if row.ParentID != nil {
		parent, err := c.store.ServerByID(ctx, *row.ParentID)
		if err != nil {
			return nil, err
		}
		rows[0].Config, rows[0].Client = parent.Config, row.Client
	}
	groupIDs, err := c.store.ServerGroupIDs(ctx, id)
	return &Server{Server: rows[0], GroupIDs: groupIDs}, err
}
