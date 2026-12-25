package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"goboard/internal/store"
	"goboard/internal/store/db"
)

// ResetMethod 是套餐的流量重置方式。
type ResetMethod string

const (
	// ResetSystem 使用系统设置中的默认方式，由 Settings.ResolveReset 解析
	ResetSystem             ResetMethod = "system"
	ResetNever              ResetMethod = "never"
	ResetMonthlyFirst       ResetMethod = "monthly_first"
	ResetMonthlyAnniversary ResetMethod = "monthly_anniversary"
	ResetYearlyFirst        ResetMethod = "yearly_first"
	ResetYearlyAnniversary  ResetMethod = "yearly_anniversary"
)

func (m ResetMethod) valid() bool {
	return slices.Contains([]ResetMethod{ResetSystem, ResetNever, ResetMonthlyFirst, ResetMonthlyAnniversary, ResetYearlyFirst,
		ResetYearlyAnniversary}, m)
}

// Next 返回 now 之后的下一次重置时间，按 now 所在时区的零点计算。
// 不需要重置时返回 nil：长期有效、已过期，或到期前不再重置。
func (m ResetMethod) Next(now time.Time, expiredAt *time.Time) *time.Time {
	if expiredAt == nil || !expiredAt.After(now) {
		return nil
	}
	var next time.Time
	year, month, _ := now.Date()
	_, expMonth, expDay := expiredAt.In(now.Location()).Date()
	switch m {
	case ResetNever:
		return nil
	case ResetMonthlyFirst:
		next = time.Date(year, month+1, 1, 0, 0, 0, 0, now.Location())
	case ResetYearlyFirst:
		next = time.Date(year+1, time.January, 1, 0, 0, 0, 0, now.Location())
	case ResetMonthlyAnniversary:
		next = nextMonthDay(now, expDay)
	case ResetYearlyAnniversary:
		if next = clampedDate(year, expMonth, expDay, now.Location()); !next.After(now) {
			next = clampedDate(year+1, expMonth, expDay, now.Location())
		}
	case ResetSystem:
		panic("计算重置时间前需要解析跟随系统的重置方式")
	default:
		panic("未知流量重置方式：" + string(m))
	}
	if !next.Before(*expiredAt) {
		return nil
	}
	next = next.UTC()
	return &next
}

// clampedDate 在当月没有 day 这一天时取当月最后一天。
func clampedDate(year int, month time.Month, day int, loc *time.Location) time.Time {
	lastDay := time.Date(year, month+1, 0, 0, 0, 0, 0, loc).Day()
	return time.Date(year, month, min(day, lastDay), 0, 0, 0, 0, loc)
}

// ResolveReset 返回实际生效的重置方式，跟随系统时取默认方式。
func (s *Settings) ResolveReset(method ResetMethod) ResetMethod {
	if method == ResetSystem {
		return s.Subscribe.DefaultResetMethod
	}
	return method
}

// nextMonthDay 返回 now 之后第一个每月 day 日的零点。
func nextMonthDay(now time.Time, day int) time.Time {
	year, month, _ := now.Date()
	next := clampedDate(year, month, day, now.Location())
	if !next.After(now) {
		next = clampedDate(year, month+1, day, now.Location())
	}
	return next
}

// NextReset 返回使用该重置方式的用户在 now 之后的下一次重置时间，跟随系统时取默认方式。
func (s *Settings) NextReset(method ResetMethod, now time.Time, expiredAt *time.Time) *time.Time {
	return s.ResolveReset(method).Next(now, expiredAt)
}

// rescheduleResets 按新的重置方式重算套餐下所有用户的下次重置时间，已到时间但尚未执行的重置先补上。
func (s *Settings) rescheduleResets(ctx context.Context, tx *sql.Tx, q *db.Queries, planID int64, method ResetMethod) error {
	users, err := q.LockPlanUsers(ctx, &planID)
	if err != nil {
		return err
	}
	now := time.Now()
	for chunk := range slices.Chunk(users, batchSize) {
		var due []int64
		next := newBatch(len(chunk), 2)
		for _, u := range chunk {
			if resetDue(now, u.NextResetAt, u.ExpiredAt) {
				due = append(due, u.ID)
			}
			next.add(u.ID, s.NextReset(method, now, u.ExpiredAt))
		}
		if err := (ResetReason{Source: ResetScheduled}).clear(ctx, q, now, due); err != nil {
			return err
		}
		if err := setNextResets(ctx, tx, next); err != nil {
			return err
		}
	}
	return nil
}

func resetDue(now time.Time, nextResetAt, expiredAt *time.Time) bool {
	return nextResetAt != nil && !nextResetAt.After(now) && expiredAt != nil && expiredAt.After(now)
}

// setNextResets 批量写入下次重置时间，next 的两列为用户 ID 和时间。
func setNextResets(ctx context.Context, tx *sql.Tx, next *batch) error {
	return next.updateUsers(ctx, tx, "id, next", "user.next_reset_at = t.next")
}

// ResetSource 是流量重置的来源。
type ResetSource string

const (
	ResetScheduled ResetSource = "scheduled"
	ResetByAdmin   ResetSource = "admin"
	ResetByOrder   ResetSource = "order"
	ResetByGift    ResetSource = "gift_card"
	// ResetByPackage 是用户购买的流量重置包
	ResetByPackage ResetSource = "package"
)

// ResetReason 说明一次流量重置的原因，写入重置日志。
type ResetReason struct {
	Source ResetSource
	// OperatorID 是执行操作的管理员，其他来源为 nil
	OperatorID *int64
	Note       string
}

// clear 结算礼品卡流量、记录日志并清零用量，不处理下次重置时间。ids 对应的用户必须已在 q 的事务内锁定。
func (r ResetReason) clear(ctx context.Context, q *db.Queries, now time.Time, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	gifted, err := q.LockGiftedUsers(ctx, ids)
	if err != nil {
		return err
	}
	for i := range gifted {
		if err := settleGifts(ctx, q, &gifted[i]); err != nil {
			return err
		}
	}
	at := now.UTC().Truncate(time.Second)
	err = q.LogTrafficResets(ctx, db.LogTrafficResetsParams{
		Source: string(r.Source), OperatorID: r.OperatorID, Note: r.Note, Now: at, Ids: ids,
	})
	if err != nil {
		return err
	}
	return q.ClearTraffic(ctx, db.ClearTrafficParams{Now: &at, Ids: ids})
}

// settleGift 把超出套餐额度的用量从礼品卡流量中扣除，剩余可用流量不变，返回扣除的流量。
// 之后的已用流量只含套餐额度内的部分，因此礼品卡流量用掉后不会随重置恢复，也不影响折抵。
func settleGift(u *db.User) int64 {
	spent := min(u.GiftTraffic, max(0, u.Upload+u.Download-(u.TrafficLimit-u.GiftTraffic)))
	download := min(spent, u.Download)
	u.Download -= download
	u.Upload -= spent - download
	u.TrafficLimit -= spent
	u.GiftTraffic -= spent
	return spent
}

// settleGifts 结算并保存一个用户的礼品卡流量，用户必须已在 q 的事务内锁定。
func settleGifts(ctx context.Context, q *db.Queries, u *db.User) error {
	if settleGift(u) == 0 {
		return nil
	}
	return saveUsage(ctx, q, u)
}

// capUsage 在更换套餐时把带入的用量降到新套餐的额度 limit，返回是否有改动。
// 超出的部分在原套餐内用掉，不能算在剩余的礼品卡流量上；没有礼品卡流量时额度已经用完，不需要改动。
func capUsage(u *db.User, limit int64) bool {
	if u.GiftTraffic == 0 || u.Upload+u.Download <= limit {
		return false
	}
	u.Upload = min(u.Upload, limit)
	u.Download = limit - u.Upload
	return true
}

func saveUsage(ctx context.Context, q *db.Queries, u *db.User) error {
	return q.SaveGiftTraffic(ctx, db.SaveGiftTrafficParams{
		Upload: u.Upload, Download: u.Download, TrafficLimit: u.TrafficLimit, GiftTraffic: u.GiftTraffic, ID: u.ID,
	})
}

// Resets 执行流量重置。所有清零用量的操作都经过这里，以保证日志和下次重置时间完整。
type Resets struct {
	store    *store.Store
	settings *SettingsStore
}

func NewResets(s *store.Store, settings *SettingsStore) *Resets {
	return &Resets{store: s, settings: settings}
}

// LockedUser 是事务内已锁定的用户及相关套餐。
type LockedUser struct {
	db.User
	// Plans 是已加共享锁的套餐，包含用户当前的套餐；请求锁定但不存在的套餐不在其中
	Plans map[int64]*db.Plan
}

// Plan 返回用户当前的套餐，没有套餐时返回 nil。
func (u *LockedUser) Plan() *db.Plan {
	if u.PlanID == nil {
		return nil
	}
	return u.Plans[*u.PlanID]
}

// setPlan 把用户换到 plan 并保存，额度与限制取自套餐，另加礼品卡增加的部分。plan 必须已锁定，
// 到时间的重置必须已经执行。
func (u *LockedUser) setPlan(ctx context.Context, q *db.Queries, settings *Settings, plan *db.Plan, expiredAt *time.Time, now time.Time) error {
	u.PlanID, u.ExpiredAt = &plan.ID, expiredAt
	u.TrafficLimit, u.SpeedLimit, u.DeviceLimit = plan.TrafficLimit+u.GiftTraffic, plan.SpeedLimit, plan.DeviceLimit
	if u.DeviceLimit != nil {
		devices := *u.DeviceLimit + u.GiftDevices
		u.DeviceLimit = &devices
	}
	return u.savePlan(ctx, q, settings, now)
}

// savePlan 保存用户的套餐、有效期、额度与限制，并重算下次重置时间。
func (u *LockedUser) savePlan(ctx context.Context, q *db.Queries, settings *Settings, now time.Time) error {
	u.NextResetAt = settings.NextReset(ResetMethod(u.Plan().ResetMethod), now, u.ExpiredAt)
	return q.SaveUserPlan(ctx, db.SaveUserPlanParams{
		PlanID: u.PlanID, ExpiredAt: u.ExpiredAt, NextResetAt: u.NextResetAt, TrafficLimit: u.TrafficLimit, SpeedLimit: u.SpeedLimit,
		DeviceLimit: u.DeviceLimit, GiftTraffic: u.GiftTraffic, GiftDevices: u.GiftDevices, PaidUntil: u.PaidUntil, ID: u.ID,
	})
}

// LockUserWithPlans 锁定用户、用户当前的套餐和 planIDs 指定的其他套餐，必须在 Store.Tx 内调用。
// 固定先按 ID 升序锁套餐、后锁用户，与修改套餐的顺序一致。用户不存在时返回 sql.ErrNoRows；
// 加锁期间用户换了套餐时返回 store.ErrRetry，原样返回它，Store.Tx 会重新执行。
func LockUserWithPlans(ctx context.Context, q *db.Queries, userID int64, planIDs ...int64) (*LockedUser, error) {
	return lockUserWithPlans(ctx, q, userID, planIDs, nil)
}

// LockUserForPlan 与 LockUserWithPlans 相同，但对 planID 加独占锁，用于依次检查套餐的剩余名额。
func LockUserForPlan(ctx context.Context, q *db.Queries, userID, planID int64) (*LockedUser, error) {
	return lockUserWithPlans(ctx, q, userID, []int64{planID}, &planID)
}

func lockUserWithPlans(ctx context.Context, q *db.Queries, userID int64, planIDs []int64, exclusive *int64) (*LockedUser, error) {
	current, err := q.UserPlanID(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := slices.Clone(planIDs)
	if current != nil {
		ids = append(ids, *current)
	}
	slices.Sort(ids)
	out := &LockedUser{Plans: map[int64]*db.Plan{}}
	for _, id := range slices.Compact(ids) {
		lock := q.SharePlan
		if exclusive != nil && *exclusive == id {
			lock = q.LockPlan
		}
		plan, err := lock(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out.Plans[id] = &plan
	}
	if out.User, err = q.LockUser(ctx, userID); err != nil {
		return nil, err
	}
	if out.PlanID != nil && out.Plan() == nil {
		return nil, store.ErrRetry
	}
	return out, nil
}

// Reset 在调用方的事务内清零一个用户的用量，重算下次重置时间并记录日志。
// user 和 plan 必须已在 q 的事务内按先套餐后用户的顺序锁定，通常来自 LockUserWithPlans；
// plan 是用户当前的套餐，没有套餐时为 nil。返回后 user 的字段与数据库一致。
func (r *Resets) Reset(ctx context.Context, q *db.Queries, user *db.User, plan *db.Plan, reason ResetReason) error {
	if (plan == nil) != (user.PlanID == nil) || plan != nil && plan.ID != *user.PlanID {
		return fmt.Errorf("重置用户 %d 的流量时传入的不是当前套餐", user.ID)
	}
	now := time.Now()
	var next *time.Time
	if plan != nil {
		next = r.settings.Get().NextReset(ResetMethod(plan.ResetMethod), now, user.ExpiredAt)
	}
	if err := reason.clear(ctx, q, now, []int64{user.ID}); err != nil {
		return err
	}
	if err := q.SetNextReset(ctx, db.SetNextResetParams{NextResetAt: next, ID: user.ID}); err != nil {
		return err
	}
	settleGift(user)
	at := now.UTC().Truncate(time.Second)
	user.Upload, user.Download, user.NextResetAt, user.LastResetAt = 0, 0, next, &at
	user.ResetCount++
	return nil
}

// RunDue 清零到达重置时间的用户流量，并安排下一次重置。
func (r *Resets) RunDue(ctx context.Context, now time.Time) error {
	for {
		var n int
		err := r.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) (err error) {
			n, err = r.runBatch(ctx, tx, q, now)
			return err
		})
		if err != nil || n == 0 {
			return err
		}
	}
}

// runBatch 处理一批用户并返回数量。加锁时从不等待，不受先套餐后用户的顺序约束。正被其他事务修改的用户和套餐留给下一轮，避免用旧的重置方式计算。
func (r *Resets) runBatch(ctx context.Context, tx *sql.Tx, q *db.Queries, now time.Time) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT user.id, user.expired_at, plan.reset_method
		FROM user FORCE INDEX (idx_next_reset) STRAIGHT_JOIN plan ON plan.id = user.plan_id
		WHERE user.next_reset_at <= ?
		ORDER BY user.next_reset_at
		LIMIT ?
		FOR UPDATE OF user SKIP LOCKED
		FOR SHARE OF plan SKIP LOCKED`, now.UTC().Truncate(time.Second), batchSize)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	settings := r.settings.Get()
	var due []int64
	next := newBatch(batchSize, 2)
	for rows.Next() {
		var (
			id        int64
			expiredAt *time.Time
			method    ResetMethod
		)
		if err := rows.Scan(&id, &expiredAt, &method); err != nil {
			return 0, err
		}
		if expiredAt != nil && expiredAt.After(now) {
			due = append(due, id)
		}
		next.add(id, settings.NextReset(method, now, expiredAt))
	}
	if err := rows.Err(); err != nil || next.n == 0 {
		return 0, err
	}
	if err := (ResetReason{Source: ResetScheduled}).clear(ctx, q, now, due); err != nil {
		return 0, err
	}
	return next.n, setNextResets(ctx, tx, next)
}
