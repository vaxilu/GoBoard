package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// UserAction 是对一批用户执行的操作。
type UserAction string

const (
	// ActionBan、ActionDelete 跳过管理员
	ActionBan               UserAction = "ban"
	ActionUnban             UserAction = "unban"
	ActionResetTraffic      UserAction = "reset_traffic"
	ActionResetSubscription UserAction = "reset_subscription"
	// ActionExtend 调整到期天数，跳过长期有效的用户
	ActionExtend  UserAction = "extend"
	ActionSetPlan UserAction = "set_plan"
	ActionDelete  UserAction = "delete"
)

// UserActionParams 是操作的参数，只使用与操作对应的字段。
type UserActionParams struct {
	// Days 为正数时延长，已过期的用户从现在起算；为负数时提前
	Days   int32 `json:"days,omitempty"`
	PlanID int64 `json:"plan_id,omitempty"`
	// ExpiredAt 是更换套餐后的到期时间，为 nil 时保持不变，没有到期时间的用户将长期有效
	ExpiredAt *time.Time `json:"expired_at,omitempty"`
	Note      string     `json:"note,omitempty"`
}

// NewUserBatch 是一次批量操作。
type NewUserBatch struct {
	RequestID RequestID
	Action    UserAction
	UserScope
	UserActionParams
	// Expected 是管理员确认的人数，范围不是指定用户时必填
	Expected int64
}

type UserBatchStatus string

const (
	BatchRunning UserBatchStatus = "running"
	BatchStopped UserBatchStatus = "stopped"
	BatchDone    UserBatchStatus = "done"
	// BatchRevoked 表示操作者改了密码，或被封禁、删除、撤销管理员，剩余用户没有处理
	BatchRevoked UserBatchStatus = "revoked"
	// BatchFailed 表示没有任务继续执行，可以由管理员继续。不写入数据库，数据库中仍为 BatchRunning
	BatchFailed UserBatchStatus = "failed"
)

// UserBatches 在后台分批执行对大量用户的操作。
type UserBatches struct {
	store    *store.Store
	users    *Users
	settings *SettingsStore
	jobs     *Jobs
	// batchSize 是每个事务处理的用户数，测试时可以调小
	batchSize int
}

const userBatchJob = "user.batch"

type userBatchStep struct {
	ID int64 `json:"id"`
}

func NewUserBatches(s *store.Store, users *Users, settings *SettingsStore, jobs *Jobs) *UserBatches {
	b := &UserBatches{store: s, users: users, settings: settings, jobs: jobs, batchSize: 200}
	jobs.Handle(userBatchJob, b.run)
	return b
}

const maxExtendDays = 3650

func (in *NewUserBatch) normalize() error {
	params := UserActionParams{}
	switch in.Action {
	case ActionBan, ActionUnban, ActionResetSubscription, ActionDelete:
	case ActionResetTraffic:
		params.Note = in.Note
		if err := normalizeText("原因", &params.Note, maxNote); err != nil {
			return err
		}
	case ActionExtend:
		if params.Days = in.Days; in.Days == 0 || in.Days > maxExtendDays || in.Days < -maxExtendDays {
			return httpx.Invalidf("天数应在 1 到 %d 之间", maxExtendDays)
		}
	case ActionSetPlan:
		params.PlanID = in.PlanID
		var err error
		if params.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
			return err
		}
	default:
		return httpx.Invalid("不支持的批量操作")
	}
	in.UserActionParams = params
	return in.UserScope.normalize()
}

// Start 确定范围内的用户并开始执行，返回用户数。之后才符合条件的用户不受影响。重复提交时返回原操作的用户数。
// operator 是通过登录校验时读到的账号，之后改过密码的不会执行。
func (b *UserBatches) Start(ctx context.Context, operator *db.User, in NewUserBatch) (int, error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	hash, err := in.RequestID.fingerprint(operator.ID, struct {
		Action UserAction
		Scope  UserScope
		Params UserActionParams
	}{in.Action, in.UserScope, in.UserActionParams})
	if err != nil {
		return 0, err
	}
	// 先于其他检查：执行后范围内的人数已经变化
	if total, submitted, err := b.submitted(ctx, in.RequestID, hash); submitted || err != nil {
		return total, err
	}
	if in.Action == ActionSetPlan {
		if _, err := b.store.PlanByID(ctx, in.PlanID); err != nil {
			return 0, missingPlan(err)
		}
	}
	where, err := b.users.where(&in.UserScope)
	if err != nil {
		return 0, err
	}
	ids, err := b.users.ids(ctx, where)
	if err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, httpx.Invalid("没有符合条件的用户")
	}
	// 从确认到提交之间会有用户注册或状态变化，允许多出 1%
	if in.Scope != ScopeUsers && int64(len(ids)) > in.Expected+in.Expected/100 {
		return 0, httpx.Conflictf("符合条件的用户增加到 %d 个，请重新确认", len(ids))
	}
	params, err := marshalStored(in.UserActionParams)
	if err != nil {
		return 0, err
	}
	list, err := marshalStored(ids)
	if err != nil {
		return 0, err
	}
	err = b.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		id, err := q.CreateUserBatch(ctx, db.CreateUserBatchParams{
			RequestID: string(in.RequestID), RequestHash: hash, OperatorID: operator.ID, OperatorVersion: &operator.TokenVersion,
			Action: string(in.Action), Params: params, Total: int32(len(ids)),
		})
		if err != nil {
			return err
		}
		if err := q.CreateUserBatchTarget(ctx, db.CreateUserBatchTargetParams{BatchID: id, UserIds: list}); err != nil {
			return err
		}
		return b.enqueue(ctx, q, id)
	})
	// 相同的请求同时到达
	if store.IsDuplicate(err) {
		total, _, err := b.submitted(ctx, in.RequestID, hash)
		return total, err
	}
	return len(ids), err
}

// submitted 返回相同请求已经创建的操作的用户数，请求 ID 相同但内容不同时返回 409。
func (b *UserBatches) submitted(ctx context.Context, id RequestID, hash string) (total int, ok bool, err error) {
	row, err := b.store.UserBatchByRequest(ctx, string(id))
	if err != nil {
		return 0, false, ignoreNoRows(err)
	}
	if row.RequestHash != hash {
		return 0, false, errRequestReused
	}
	return int(row.Total), true, nil
}

func (b *UserBatches) enqueue(ctx context.Context, q *db.Queries, id int64) error {
	return b.jobs.Enqueue(ctx, q, userBatchJob, userBatchStep{id}, JobOptions{Key: fmt.Sprint(id)})
}

// List 返回执行中和最近一天内结束的批量操作。
func (b *UserBatches) List(ctx context.Context) ([]db.ListUserBatchesRow, error) {
	rows, err := b.store.ListUserBatches(ctx, time.Now().UTC().AddDate(0, 0, -1))
	for i := range rows {
		if row := &rows[i]; UserBatchStatus(row.Status) == BatchRunning && !row.Queued {
			row.Status = string(BatchFailed)
		}
	}
	return rows, err
}

// Resume 从保存的进度继续执行 BatchFailed 的操作。
func (b *UserBatches) Resume(ctx context.Context, id int64) error {
	return b.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		row, err := q.LockUserBatch(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if UserBatchStatus(row.Status) != BatchRunning {
			return errBatchFinished
		}
		queued, err := q.UserBatchQueued(ctx, id)
		if err != nil {
			return err
		}
		if queued {
			return httpx.Conflict("该操作正在执行")
		}
		return b.enqueue(ctx, q, id)
	})
}

var errBatchFinished = httpx.Conflict("该操作已经结束")

// Stop 停止执行，已处理的用户不会还原。
func (b *UserBatches) Stop(ctx context.Context, id int64) error {
	return b.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error { return finishUserBatch(ctx, q, id, BatchStopped) })
}

func finishUserBatch(ctx context.Context, q *db.Queries, id int64, status UserBatchStatus) error {
	n, err := q.FinishUserBatch(ctx, db.FinishUserBatchParams{Status: string(status), ID: id})
	if err == nil && n == 0 {
		return errBatchFinished
	}
	return firstError(err, q.DeleteUserBatchTarget(ctx, id))
}

// Purge 删除 30 天前结束的记录。
func (b *UserBatches) Purge(ctx context.Context) error {
	before := time.Now().UTC().AddDate(0, 0, -30)
	return deleteInBatches(func() (int64, error) { return b.store.PurgeUserBatches(ctx, before) })
}

// run 依次处理各批用户。接近任务时限时交给新的任务继续。
func (b *UserBatches) run(ctx context.Context, job userBatchStep) error {
	deadline := time.Now().Add(jobTimeout / 2)
	for time.Now().Before(deadline) {
		if finished, err := b.step(ctx, job.ID); err != nil || finished {
			return err
		}
	}
	return b.enqueue(ctx, b.store.Queries, job.ID)
}

// step 处理一批用户并保存进度。两者在同一事务内，任务重复执行时不会重复处理。
// 每批开始前核对操作者，改过密码、已封禁、删除或不再是管理员时停止。
func (b *UserBatches) step(ctx context.Context, id int64) (finished bool, err error) {
	err = b.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		row, err := q.LockUserBatch(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			finished = true
			return nil
		}
		if err != nil {
			return err
		}
		if finished = UserBatchStatus(row.Status) != BatchRunning; finished {
			return nil
		}
		if finished = row.Processed >= row.Total; finished {
			return finishUserBatch(ctx, q, id, BatchDone)
		}
		operator, err := q.UserByID(ctx, row.OperatorID)
		if ignoreNoRows(err) != nil {
			return err
		}
		changedPassword := row.OperatorVersion != nil && *row.OperatorVersion != operator.TokenVersion
		if finished = !operator.IsAdmin || operator.Banned || changedPassword; finished {
			return finishUserBatch(ctx, q, id, BatchRevoked)
		}
		var raw []byte
		slice := fmt.Sprintf("$[%d to %d]", row.Processed, int(row.Processed)+b.batchSize-1)
		if err := tx.QueryRowContext(ctx, "SELECT JSON_EXTRACT(user_ids, ?) FROM user_batch_target WHERE batch_id = ?", slice, id).Scan(&raw); err != nil {
			return err
		}
		var ids []int64
		if err := json.Unmarshal(raw, &ids); err != nil {
			return Permanent(err)
		}
		var params UserActionParams
		if err := json.Unmarshal(row.Params, &params); err != nil {
			return Permanent(err)
		}
		changed, err := b.apply(ctx, tx, q, UserAction(row.Action), params, row.OperatorID, ids)
		if err != nil {
			return err
		}
		return q.AdvanceUserBatch(ctx, db.AdvanceUserBatchParams{Processed: int32(len(ids)), Changed: int32(changed), ID: id})
	})
	return finished, err
}

// lockUsersWithPlans 与 LockUserWithPlans 相同，用于一批用户：先按 ID 升序锁套餐，后锁用户。
func lockUsersWithPlans(ctx context.Context, q *db.Queries, userIDs []int64, planIDs ...int64) ([]db.User, map[int64]*db.Plan, error) {
	current, err := q.PlanIDsOfUsers(ctx, userIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, id := range current {
		planIDs = append(planIDs, *id)
	}
	slices.Sort(planIDs)
	plans := map[int64]*db.Plan{}
	for _, id := range slices.Compact(planIDs) {
		plan, err := q.SharePlan(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		plans[id] = &plan
	}
	users, err := q.LockUsers(ctx, userIDs)
	if err != nil {
		return nil, nil, err
	}
	for _, user := range users {
		if user.PlanID != nil && plans[*user.PlanID] == nil {
			return nil, nil, store.ErrRetry
		}
	}
	return users, plans, nil
}

// apply 在事务内对一批用户执行操作，返回实际修改的数量。已删除的用户会被跳过。
func (b *UserBatches) apply(ctx context.Context, tx *sql.Tx, q *db.Queries, action UserAction, params UserActionParams, operator int64, ids []int64) (int, error) {
	var planIDs []int64
	if action == ActionSetPlan {
		planIDs = append(planIDs, params.PlanID)
	}
	users, plans, err := lockUsersWithPlans(ctx, q, ids, planIDs...)
	if err != nil {
		return 0, err
	}
	switch action {
	case ActionBan:
		users = slices.DeleteFunc(users, func(u db.User) bool { return u.Banned || u.IsAdmin })
		return len(users), setUsersBanned(ctx, q, users, true)
	case ActionUnban:
		users = slices.DeleteFunc(users, func(u db.User) bool { return !u.Banned || u.IsAdmin })
		return len(users), setUsersBanned(ctx, q, users, false)
	case ActionResetTraffic:
		reason := ResetReason{Source: ResetByAdmin, OperatorID: &operator, Note: params.Note}
		if err := reason.clear(ctx, q, time.Now(), userIDs(users)); err != nil {
			return 0, err
		}
		return len(users), b.reschedule(ctx, tx, users, plans)
	case ActionResetSubscription:
		return len(users), resetCredentials(ctx, tx, users)
	case ActionExtend:
		if err := resetOverdue(ctx, q, users); err != nil {
			return 0, err
		}
		if users = extendUsers(users, params.Days, time.Now()); len(users) == 0 {
			return 0, nil
		}
		if err := firstError(saveExpiry(ctx, tx, users), moveOrders(ctx, q, users...)); err != nil {
			return 0, err
		}
		return len(users), b.reschedule(ctx, tx, users, plans)
	case ActionSetPlan:
		plan := plans[params.PlanID]
		if plan == nil || len(users) == 0 {
			return 0, nil
		}
		if err := resetOverdue(ctx, q, users); err != nil {
			return 0, err
		}
		err := q.SetUsersPlan(ctx, db.SetUsersPlanParams{
			PlanID: &plan.ID, TrafficLimit: plan.TrafficLimit, SpeedLimit: plan.SpeedLimit, DeviceLimit: plan.DeviceLimit,
			ExpiredAt: params.ExpiredAt, Ids: userIDs(users),
		})
		if err != nil {
			return 0, err
		}
		for i := range users {
			users[i].PlanID = &plan.ID
			if params.ExpiredAt != nil {
				users[i].ExpiredAt = params.ExpiredAt
			}
		}
		if err := moveOrders(ctx, q, users...); err != nil {
			return 0, err
		}
		return len(users), b.reschedule(ctx, tx, users, plans)
	case ActionDelete:
		return deleteUsers(ctx, q, users)
	default:
		return 0, Permanent(fmt.Errorf("未知批量操作：%s", action))
	}
}

func userIDs(users []db.User) []int64 {
	ids := make([]int64, len(users))
	for i, u := range users {
		ids[i] = u.ID
	}
	return ids
}

func setUsersBanned(ctx context.Context, q *db.Queries, users []db.User, banned bool) error {
	if len(users) == 0 {
		return nil
	}
	ids := userIDs(users)
	if err := q.SetUsersBanned(ctx, db.SetUsersBannedParams{Banned: banned, Ids: ids}); err != nil || !banned {
		return err
	}
	emails := make([]string, len(users))
	for i, u := range users {
		emails[i] = u.Email
	}
	return firstError(q.DeleteSessionsOfUsers(ctx, ids), q.DeleteLoginTokensOfUsers(ctx, ids), q.DeleteEmailCodesOf(ctx, emails))
}

// resetOverdue 补上已到时间但定时任务尚未执行的重置，之后才能改写下次重置时间。
func resetOverdue(ctx context.Context, q *db.Queries, users []db.User) error {
	now := time.Now()
	due := slices.DeleteFunc(slices.Clone(users), func(u db.User) bool { return !resetDue(now, u.NextResetAt, u.ExpiredAt) })
	return ResetReason{Source: ResetScheduled}.clear(ctx, q, now, userIDs(due))
}

// reschedule 按用户当前的套餐和到期时间重算下次重置时间。
func (b *UserBatches) reschedule(ctx context.Context, tx *sql.Tx, users []db.User, plans map[int64]*db.Plan) error {
	if len(users) == 0 {
		return nil
	}
	settings, now, next := b.settings.Get(), time.Now(), newBatch(len(users), 2)
	for _, u := range users {
		var at *time.Time
		if u.PlanID != nil {
			at = settings.NextReset(ResetMethod(plans[*u.PlanID].ResetMethod), now, u.ExpiredAt)
		}
		next.add(u.ID, at)
	}
	return setNextResets(ctx, tx, next)
}

// extendUsers 返回需要修改到期时间的用户，其中的 ExpiredAt 已更新。
func extendUsers(users []db.User, days int32, now time.Time) []db.User {
	now = now.UTC().Truncate(time.Second)
	var out []db.User
	for _, u := range users {
		if u.ExpiredAt == nil {
			continue
		}
		from := *u.ExpiredAt
		if days > 0 && from.Before(now) {
			from = now
		}
		if expiredAt, err := normalizeExpiry(new(from.AddDate(0, 0, int(days)))); err == nil {
			u.ExpiredAt = expiredAt
			out = append(out, u)
		}
	}
	return out
}

func saveExpiry(ctx context.Context, tx *sql.Tx, users []db.User) error {
	rows := newBatch(len(users), 2)
	for _, u := range users {
		rows.add(u.ID, *u.ExpiredAt)
	}
	return rows.updateUsers(ctx, tx, "id, expired_at", "user.expired_at = t.expired_at, user.version = user.version + 1")
}

func resetCredentials(ctx context.Context, tx *sql.Tx, users []db.User) error {
	if len(users) == 0 {
		return nil
	}
	rows := newBatch(len(users), 3)
	for _, u := range users {
		rows.add(u.ID, uuid.NewString(), newSubscribeToken())
	}
	return rows.updateUsers(ctx, tx, "id, uuid, token", "user.uuid = t.uuid, user.subscribe_token = t.token")
}

// deleteUsers 删除管理员以外的用户，跳过暂时不能删除的。
func deleteUsers(ctx context.Context, q *db.Queries, users []db.User) (n int, err error) {
	for i := range users {
		if users[i].IsAdmin {
			continue
		}
		err := deleteUser(ctx, q, &users[i])
		var refused *httpx.Error
		if errors.As(err, &refused) {
			continue
		}
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
