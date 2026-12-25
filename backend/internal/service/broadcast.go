package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Broadcast 是一次群发。主题和内容为纯文本，可以使用 broadcastVars 中的变量。
// 全部用户和没有指定封禁状态的筛选条件不含封禁的用户。
type Broadcast struct {
	RequestID RequestID `json:"-"`
	UserScope
	MailContent
}

// BroadcastStatus 是群发的状态。
type BroadcastStatus string

const (
	BroadcastSending BroadcastStatus = "sending"
	// BroadcastPaused 表示邮件积压或大量发送失败，稍后自动继续
	BroadcastPaused  BroadcastStatus = "paused"
	BroadcastStopped BroadcastStatus = "stopped"
	BroadcastDone    BroadcastStatus = "done"
)

// broadcastStep 是安排下一批邮件的任务，进度保存在 mail_broadcast。
type broadcastStep struct {
	ID int64 `json:"id"`
}

const (
	broadcastBatch    = 100
	maxBroadcastRunes = 20_000
	// broadcastPause 是暂停时再次检查的间隔
	broadcastPause = time.Minute
)

func (b *Broadcast) normalize() error {
	if err := normalizeText("邮件主题", &b.Subject, 200); err != nil {
		return err
	}
	b.Content = strings.TrimSpace(b.Content)
	if b.Subject == "" || b.Content == "" {
		return httpx.Invalid("请填写邮件主题和内容")
	}
	if utf8.RuneCountInString(b.Content) > maxBroadcastRunes {
		return httpx.Invalidf("邮件内容不能超过 %d 个字符", maxBroadcastRunes)
	}
	for _, m := range mailPlaceholder.FindAllStringSubmatch(b.Subject+b.Content, -1) {
		if !slices.Contains(broadcastVars, m[1]) {
			return httpx.Invalidf("群发邮件没有变量 {{%s}}", m[1])
		}
	}
	return b.UserScope.normalize()
}

// Broadcast 由管理员 operator 开始群发，返回收件人数量。邮件在后台分批发送，重复提交时返回原来的数量。
func (m *Mailer) Broadcast(ctx context.Context, operator int64, b Broadcast) (int64, error) {
	if err := b.normalize(); err != nil {
		return 0, err
	}
	hash, err := b.RequestID.fingerprint(operator, b)
	if err != nil {
		return 0, err
	}
	if total, submitted, err := m.submitted(ctx, b.RequestID, hash); submitted || err != nil {
		return total, err
	}
	if !m.Available() {
		return 0, httpx.Invalid("请先填写发件服务器")
	}
	maxID, err := m.store.MaxUserID(ctx)
	if err != nil {
		return 0, err
	}
	where, err := m.recipientsWhere(&b)
	if err != nil {
		return 0, err
	}
	// 在线状态随时变化且重启后清空，因此提交时就确定收件人
	if b.Filter.usesOnline() {
		if b.UserIDs, err = m.users.ids(ctx, where); err != nil {
			return 0, err
		}
		b.Scope, b.Filter = ScopeUsers, UserFilter{}
		where = userIDsIn(b.UserIDs)
	}
	list, err := marshalStored(b.UserIDs)
	if err != nil {
		return 0, err
	}
	b.UserIDs = nil
	var total int64
	if err := m.store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM user WHERE "+where.text, where.args...).Scan(&total); err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, httpx.Invalid("没有符合条件的用户")
	}
	content, err := marshalStored(b)
	if err != nil {
		return 0, err
	}
	err = m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		id, err := q.CreateBroadcast(ctx, db.CreateBroadcastParams{
			RequestID: sql.NullString{String: string(b.RequestID), Valid: true}, RequestHash: sql.NullString{String: hash, Valid: true},
			Subject: b.Subject, Content: content, MaxID: maxID, Total: total,
		})
		if err != nil {
			return err
		}
		if b.Scope == ScopeUsers {
			if err := q.CreateBroadcastTarget(ctx, db.CreateBroadcastTargetParams{BroadcastID: id, UserIds: list}); err != nil {
				return err
			}
		}
		return m.nextBatch(ctx, q, id, time.Time{})
	})
	if store.IsDuplicate(err) {
		total, _, err := m.submitted(ctx, b.RequestID, hash)
		return total, err
	}
	return total, err
}

// submitted 与 UserBatches.submitted 相同，返回收件人数量。
func (m *Mailer) submitted(ctx context.Context, id RequestID, hash string) (total int64, ok bool, err error) {
	row, err := m.store.BroadcastByRequest(ctx, sql.NullString{String: string(id), Valid: true})
	if err != nil {
		return 0, false, ignoreNoRows(err)
	}
	if row.RequestHash.String != hash {
		return 0, false, errRequestReused
	}
	return row.Total, true, nil
}

// nextBatch 安排处理下一批。以群发 ID 去重，任务因崩溃重复执行时不会产生两条并行的任务链。
func (m *Mailer) nextBatch(ctx context.Context, q *db.Queries, id int64, at time.Time) error {
	return m.jobs.Enqueue(ctx, q, broadcastJob, broadcastStep{id}, JobOptions{
		RunAt: at, Priority: JobBulk, Key: strconv.FormatInt(id, 10),
	})
}

// Broadcasts 返回进行中和最近一天内结束的群发。
func (m *Mailer) Broadcasts(ctx context.Context) ([]db.ListBroadcastsRow, error) {
	return m.store.ListBroadcasts(ctx, time.Now().UTC().AddDate(0, 0, -1))
}

// StopBroadcast 停止群发，已经安排但尚未发出的邮件也不再发送。
func (m *Mailer) StopBroadcast(ctx context.Context, id int64) error {
	return m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error { return finishBroadcast(ctx, q, id, BroadcastStopped) })
}

func finishBroadcast(ctx context.Context, q *db.Queries, id int64, status BroadcastStatus) error {
	n, err := q.FinishBroadcast(ctx, db.FinishBroadcastParams{Status: string(status), ID: id})
	if err == nil && n == 0 {
		return httpx.Conflict("该群发已经结束")
	}
	return firstError(err, q.DeleteBroadcastTarget(ctx, id))
}

func (m *Mailer) recipientsWhere(b *Broadcast) (sqlCondition, error) {
	where, err := m.users.where(&b.UserScope)
	if b.mailExcludesBanned() {
		where = joinConditions("AND", []sqlCondition{where, {text: "NOT user.banned"}})
	}
	return where, err
}

// recipients 返回 row.AfterID 之后的一批收件人。
func (m *Mailer) recipients(ctx context.Context, tx *sql.Tx, q *db.Queries, b Broadcast, row db.MailBroadcast) ([]db.UsersWithPlanRow, error) {
	if b.Scope == ScopeUsers {
		ids, err := queryIDs(ctx, tx, `SELECT user.id
			FROM mail_broadcast_target target
			JOIN JSON_TABLE(target.user_ids, '$[*]' COLUMNS (id BIGINT PATH '$')) picked
			JOIN user ON user.id = picked.id
			WHERE target.broadcast_id = ? AND picked.id > ?
			ORDER BY picked.id
			LIMIT ?`, row.ID, row.AfterID, broadcastBatch)
		if err != nil {
			return nil, err
		}
		return q.UsersWithPlan(ctx, ids)
	}
	where, err := m.recipientsWhere(&b)
	if err != nil {
		return nil, err
	}
	ids, err := queryIDs(ctx, tx, "SELECT user.id FROM user WHERE user.id > ? AND user.id <= ? AND "+where.text+" ORDER BY user.id LIMIT ?",
		slices.Concat([]any{row.AfterID, row.MaxID}, where.args, []any{broadcastBatch})...)
	if err != nil {
		return nil, err
	}
	return q.UsersWithPlan(ctx, ids)
}

// broadcastBatch 把一批邮件错开时间加入队列，再安排下一批。进度与邮件在同一事务内保存，重复执行不会重复安排。
func (m *Mailer) broadcastBatch(ctx context.Context, step broadcastStep) error {
	now := time.Now()
	return m.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		row, err := q.LockBroadcast(ctx, step.ID)
		if err != nil {
			return ignoreNoRows(err)
		}
		switch BroadcastStatus(row.Status) {
		case BroadcastSending, BroadcastPaused:
		case BroadcastStopped, BroadcastDone:
			return nil
		default:
			return Permanent(fmt.Errorf("未知群发状态：%s", row.Status))
		}
		paused, err := m.congested(ctx, q, now)
		if err != nil {
			return err
		}
		if paused {
			if err := q.PauseBroadcast(ctx, row.ID); err != nil {
				return err
			}
			return m.nextBatch(ctx, q, row.ID, now.Add(broadcastPause))
		}
		var b Broadcast
		if err := json.Unmarshal(row.Content, &b); err != nil {
			return Permanent(err)
		}
		users, err := m.recipients(ctx, tx, q, b, row)
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return finishBroadcast(ctx, q, row.ID, BroadcastDone)
		}
		site := m.settings.Get().Site
		for i, u := range users {
			vars := broadcastValues(site, u, now)
			plain := func(s string) string { return s }
			err := m.sendBulk(ctx, q, Mail{Template: MailNotify, To: u.User.Email, BroadcastID: row.ID, Vars: map[string]string{
				"subject": expandMail(b.Subject, vars, plain), "content": expandMail(b.Content, vars, plain),
			}}, now.Add(time.Duration(i)*bulkInterval))
			if err != nil {
				return err
			}
		}
		err = q.AdvanceBroadcast(ctx, db.AdvanceBroadcastParams{
			AfterID: users[len(users)-1].User.ID, Count: int64(len(users)), ID: row.ID,
		})
		if err != nil {
			return err
		}
		return m.nextBatch(ctx, q, row.ID, now.Add(time.Duration(len(users))*bulkInterval))
	})
}

// broadcastVars 是群发内容可以使用的变量。
var broadcastVars = []string{
	"name", "url", "now", "user.id", "user.email", "user.plan", "user.expired_at",
	"user.traffic_limit", "user.traffic_used", "user.traffic_left",
}

func broadcastValues(site SiteSettings, u db.UsersWithPlanRow, now time.Time) map[string]string {
	used := u.User.Upload + u.User.Download
	// 没有套餐时到期时间没有意义，留空后使用变量的默认值
	expiredAt := ""
	if u.User.PlanID != nil {
		expiredAt = "长期有效"
		if u.User.ExpiredAt != nil {
			expiredAt = mailTime(*u.User.ExpiredAt)
		}
	}
	return map[string]string{
		"name": site.Name, "url": site.SiteURL, "now": mailTime(now),
		"user.id": strconv.FormatInt(u.User.ID, 10), "user.email": u.User.Email, "user.plan": u.PlanName, "user.expired_at": expiredAt,
		"user.traffic_limit": mailBytes(u.User.TrafficLimit), "user.traffic_used": mailBytes(used),
		"user.traffic_left": mailBytes(max(0, u.User.TrafficLimit-used)),
	}
}

// mailTime 按服务器时区显示时间，与重置流量的日期一致。
func mailTime(t time.Time) string { return t.Local().Format("2006-01-02 15:04") }

func mailBytes(n int64) string {
	const gb, mb = 1 << 30, 1 << 20
	if n >= gb {
		return strconv.FormatFloat(float64(n)/gb, 'f', 2, 64) + " GB"
	}
	return strconv.FormatFloat(float64(n)/mb, 'f', 2, 64) + " MB"
}
