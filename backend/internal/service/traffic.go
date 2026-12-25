package service

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"encoding/gob"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"goboard/internal/queue"
	"goboard/internal/store/db"
)

// Traffic 是节点上报的一个用户的实际流量，单位字节。
type Traffic struct {
	ID       int64 `json:"id"`
	Upload   int64 `json:"u"`
	Download int64 `json:"d"`
}

// ErrInvalidReport 表示节点上报的内容不合理，整批拒绝。
var ErrInvalidReport = errors.New("上报数据不正确")

const (
	// maxTrafficPerReport 约为 10 Gbps 满速跑满最长上报间隔（1 小时）的流量
	maxTrafficPerReport = 1 << 42
	// maxTotal 是累计流量的封顶值，上行加下行仍不会超出 BIGINT。
	// 不封顶时，一个恶意节点可以让某行溢出，使所有涉及该行的查询报错
	maxTotal = 1 << 61
)

// mergeTraffic 合并重复用户并按 ID 升序排列，使所有上报以相同顺序加锁，避免互相死锁。
func mergeTraffic(items []Traffic) ([]Traffic, error) {
	merged := make([]Traffic, 0, len(items))
	for _, t := range items {
		if t.Upload < 0 || t.Download < 0 || t.Upload > maxTrafficPerReport || t.Download > maxTrafficPerReport {
			return nil, ErrInvalidReport
		}
		if t.Upload+t.Download > 0 {
			merged = append(merged, t)
		}
	}
	slices.SortFunc(merged, func(a, b Traffic) int { return cmp.Compare(a.ID, b.ID) })
	out := merged[:0]
	for _, t := range merged {
		if last := len(out) - 1; last >= 0 && out[last].ID == t.ID {
			out[last].Upload += t.Upload
			out[last].Download += t.Download
			if out[last].Upload > maxTrafficPerReport || out[last].Download > maxTrafficPerReport {
				return nil, ErrInvalidReport
			}
			continue
		}
		out = append(out, t)
	}
	return out, nil
}

// serverTraffic 是一个节点的一次上报中通过检查的流量，每个用户一条。
// 日期和倍率在收到时确定，不受排队时间影响。它也是队列消息的内容，改名或改变字段类型会使排队中的消息无法读取。
type serverTraffic struct {
	ServerID    int64
	Date        string
	RatePercent int32
	Items       []Traffic
}

const (
	// directTimeout 限制直接入账的时间，不随节点断开而取消，否则这些流量会丢失
	directTimeout = time.Minute
	// chargeRetryDelay 是入账失败后重试的间隔
	chargeRetryDelay = 5 * time.Second
	// maxChargeFailures 是数据库可以连接时的最多尝试次数，避免一批无法入账的数据堵住整个队列
	maxChargeFailures = 5
)

// AddTraffic 检查节点上报的流量并放入队列。队列不可用时直接入账。
func (n *Nodes) AddTraffic(ctx context.Context, server *db.Server, items []Traffic) error {
	items, err := mergeTraffic(items)
	if err != nil || len(items) == 0 {
		return err
	}
	groupIDs, err := n.groupIDs(ctx, server)
	if err != nil {
		return err
	}
	allowed, err := n.allowedUsers(ctx, groupIDs, items, func(t Traffic) int64 { return t.ID })
	if err != nil {
		return err
	}
	items = slices.DeleteFunc(items, func(t Traffic) bool { return !allowed[t.ID] })
	if len(items) == 0 {
		return nil
	}
	n.lastOnline.record(items, func(t Traffic) int64 { return t.ID })
	now := time.Now()
	report := serverTraffic{server.ID, now.Format(time.DateOnly), server.RateRanges.At(now, server.RatePercent), items}
	var body bytes.Buffer
	if err := gob.NewEncoder(&body).Encode(report); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), directTimeout)
	defer cancel()
	err = n.queue.Publish(ctx, body.Bytes())
	if errors.Is(err, queue.ErrUnavailable) {
		return n.charge(ctx, []serverTraffic{report})
	}
	if err != nil {
		// 消息可能已在队列中，宁可少计也不重复计费
		slog.WarnContext(ctx, "流量可能没有进入队列", "server", server.ID, "users", len(items), "err", err)
	}
	return nil
}

// ChargeQueued 把队列中的一批上报入账。数据库故障时一直重试，期间后面的消息留在队列中；ctx 结束后不再重试。
func (n *Nodes) ChargeQueued(ctx context.Context, bodies [][]byte) {
	reports := make([]serverTraffic, 0, len(bodies))
	for _, body := range bodies {
		var report serverTraffic
		if err := gob.NewDecoder(bytes.NewReader(body)).Decode(&report); err != nil {
			slog.Error("无法读取排队的流量，已丢弃", "err", err)
			continue
		}
		reports = append(reports, report)
	}
	if len(reports) == 0 {
		return
	}
	for failures := 0; ; {
		err := n.charge(context.WithoutCancel(ctx), reports)
		if err == nil {
			return
		}
		if n.store.DB.PingContext(ctx) == nil {
			failures++
		}
		if errors.Is(err, errChargeUncertain) || ctx.Err() != nil || failures == maxChargeFailures {
			slog.Error("流量入账失败，已丢弃", "reports", len(reports), "err", err)
			return
		}
		slog.Error("流量入账失败，稍后重试", "reports", len(reports), "err", err)
		select {
		case <-ctx.Done():
		case <-time.After(chargeRetryDelay):
		}
	}
}

// errChargeUncertain 表示提交时出错，流量可能已经入账，重试可能重复计费。
var errChargeUncertain = errors.New("无法确定流量是否已入账")

// charge 在一个事务内把多次上报计入用户用量、用户统计和节点统计，忽略已删除的节点和用户。
func (n *Nodes) charge(ctx context.Context, reports []serverTraffic) error {
	committing := false
	err := n.store.Tx(ctx, func(tx *sql.Tx, _ *db.Queries) error {
		committing = false
		c := trafficCharge{ctx, tx}
		serverIDs := make([]int64, len(reports))
		for i, r := range reports {
			serverIDs[i] = r.ServerID
		}
		slices.Sort(serverIDs)
		servers, err := c.lock("server", slices.Compact(serverIDs))
		if err != nil {
			return err
		}
		rows := newTrafficRows(slices.DeleteFunc(slices.Clone(reports), func(r serverTraffic) bool { return !servers[r.ServerID] }))
		users, err := c.addUsers(rows.perUser())
		if err != nil {
			return err
		}
		rows = slices.DeleteFunc(rows, func(r trafficRow) bool { return !users[r.userID] })
		if err := c.addUserStats(rows); err != nil {
			return err
		}
		if err := c.addServers(rows.perServer()); err != nil {
			return err
		}
		committing = true
		return nil
	})
	if err != nil && committing {
		return fmt.Errorf("%w：%w", errChargeUncertain, err)
	}
	return err
}

// trafficRow 是一个用户在某天、某节点、某倍率下的流量，charged 是乘以倍率后计入额度的部分。
type trafficRow struct {
	userID, serverID               int64
	date                           string
	ratePercent                    int32
	upload, download               int64
	chargedUpload, chargedDownload int64
}

func (r *trafficRow) add(o trafficRow) {
	// 各项都不超过 maxTotal，相加不会溢出
	r.upload, r.download = min(r.upload+o.upload, maxTotal), min(r.download+o.download, maxTotal)
	r.chargedUpload, r.chargedDownload = min(r.chargedUpload+o.chargedUpload, maxTotal), min(r.chargedDownload+o.chargedDownload, maxTotal)
}

type trafficRows []trafficRow

// newTrafficRows 合并多次上报，按用户升序排列。每次上报分别向下取整，与逐次入账的结果相同。
func newTrafficRows(reports []serverTraffic) trafficRows {
	var rows trafficRows
	for _, r := range reports {
		rate := int64(r.RatePercent)
		for _, t := range r.Items {
			rows = append(rows, trafficRow{t.ID, r.ServerID, r.Date, r.RatePercent, t.Upload, t.Download, t.Upload * rate / 100, t.Download * rate / 100})
		}
	}
	return rows.merge(func(a, b trafficRow) int {
		return cmp.Or(cmp.Compare(a.userID, b.userID), cmp.Compare(a.date, b.date), cmp.Compare(a.serverID, b.serverID), cmp.Compare(a.ratePercent, b.ratePercent))
	})
}

// merge 按 compare 排序，并合并比较结果相等的行。
func (l trafficRows) merge(compare func(a, b trafficRow) int) trafficRows {
	slices.SortFunc(l, compare)
	out := l[:0]
	for _, r := range l {
		if last := len(out) - 1; last >= 0 && compare(out[last], r) == 0 {
			out[last].add(r)
		} else {
			out = append(out, r)
		}
	}
	return out
}

func (l trafficRows) perUser() trafficRows {
	return slices.Clone(l).merge(func(a, b trafficRow) int { return cmp.Compare(a.userID, b.userID) })
}

func (l trafficRows) perServer() trafficRows {
	return slices.Clone(l).merge(func(a, b trafficRow) int {
		return cmp.Or(cmp.Compare(a.serverID, b.serverID), cmp.Compare(a.date, b.date))
	})
}

// trafficCharge 是一次入账的事务。先锁定节点再锁定用户，都按 ID 升序，避免与其他事务互相死锁。
type trafficCharge struct {
	ctx context.Context
	tx  *sql.Tx
}

// lock 依次锁定 table 中 ids 对应的行，返回仍然存在的。
// 用连接而不是 IN：统计信息过时的时候，优化器会把 IN 当作条件扫描整张表，锁住其他行。
func (c trafficCharge) lock(table string, ids []int64) (map[int64]bool, error) {
	found := make(map[int64]bool, len(ids))
	if len(ids) == 0 {
		return found, nil
	}
	b := newBatch(len(ids), 1)
	for _, id := range ids {
		b.add(id)
	}
	rows, err := c.tx.QueryContext(c.ctx, "SELECT "+table+".id FROM (VALUES "+b.rows()+") AS t (id) STRAIGHT_JOIN "+table+
		" FORCE INDEX (PRIMARY) ON "+table+".id = t.id FOR UPDATE OF "+table, b.args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		found[id] = true
	}
	return found, rows.Err()
}

// addUsers 增加用户的已用流量，返回仍然存在的用户。
func (c trafficCharge) addUsers(rows trafficRows) (map[int64]bool, error) {
	found := make(map[int64]bool, len(rows))
	for chunk := range slices.Chunk(rows, batchSize) {
		ids, usage := make([]int64, len(chunk)), newBatch(len(chunk), 3)
		for i, r := range chunk {
			ids[i] = r.userID
			usage.add(r.userID, r.chargedUpload, r.chargedDownload)
		}
		locked, err := c.lock("user", ids)
		if err != nil {
			return nil, err
		}
		maps.Copy(found, locked)
		err = usage.updateUsers(c.ctx, c.tx, "id, up, down",
			"user.upload = LEAST(user.upload + t.up, ?), user.download = LEAST(user.download + t.down, ?)", maxTotal, maxTotal)
		if err != nil {
			return nil, err
		}
	}
	return found, nil
}

func (c trafficCharge) addUserStats(rows trafficRows) error {
	for chunk := range slices.Chunk(rows, batchSize) {
		stats := newBatch(len(chunk), 7)
		for _, r := range chunk {
			stats.add(r.userID, r.date, r.serverID, r.ratePercent, r.upload, r.download, r.chargedUpload+r.chargedDownload)
		}
		_, err := c.tx.ExecContext(c.ctx, `INSERT INTO stat_user (user_id, date, server_id, rate_percent, upload, download, charged)
			SELECT * FROM (VALUES `+stats.rows()+`) AS new (user_id, date, server_id, rate_percent, upload, download, charged)
			ON DUPLICATE KEY UPDATE upload = LEAST(stat_user.upload + new.upload, ?),
				download = LEAST(stat_user.download + new.download, ?), charged = LEAST(stat_user.charged + new.charged, ?)`,
			append(stats.args, maxTotal, maxTotal, maxTotal)...)
		if err != nil {
			return err
		}
	}
	return nil
}

// addServers 增加节点的已用流量和每日统计。
func (c trafficCharge) addServers(rows trafficRows) error {
	for chunk := range slices.Chunk(rows, batchSize) {
		stats := newBatch(len(chunk), 4)
		for _, r := range chunk {
			stats.add(r.date, r.serverID, r.upload, r.download)
		}
		_, err := c.tx.ExecContext(c.ctx, `INSERT INTO stat_server (date, server_id, upload, download)
			SELECT * FROM (VALUES `+stats.rows()+`) AS new (date, server_id, upload, download)
			ON DUPLICATE KEY UPDATE upload = LEAST(stat_server.upload + new.upload, ?),
				download = LEAST(stat_server.download + new.download, ?)`, append(stats.args, maxTotal, maxTotal)...)
		if err != nil {
			return err
		}
	}
	rows = rows.merge(func(a, b trafficRow) int { return cmp.Compare(a.serverID, b.serverID) })
	for chunk := range slices.Chunk(rows, batchSize) {
		usage := newBatch(len(chunk), 3)
		for _, r := range chunk {
			usage.add(r.serverID, r.upload, r.download)
		}
		_, err := c.tx.ExecContext(c.ctx, "UPDATE (VALUES "+usage.rows()+`) AS t (id, up, down)
			STRAIGHT_JOIN server FORCE INDEX (PRIMARY) ON server.id = t.id
			SET server.upload = LEAST(server.upload + t.up, ?), server.download = LEAST(server.download + t.down, ?),
				server.updated_at = server.updated_at`, append(usage.args, maxTotal, maxTotal)...)
		if err != nil {
			return err
		}
	}
	return nil
}
