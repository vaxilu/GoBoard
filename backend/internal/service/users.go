package service

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type UserStatus string

const (
	StatusActive    UserStatus = "active"
	StatusNone      UserStatus = "none"
	StatusExpired   UserStatus = "expired"
	StatusExhausted UserStatus = "exhausted"
	StatusBanned    UserStatus = "banned"
)

func (s UserStatus) valid() bool {
	switch s {
	case StatusActive, StatusNone, StatusExpired, StatusExhausted, StatusBanned:
		return true
	default:
		return false
	}
}

// label 是状态在导出文件中的名称。
func (s UserStatus) label() httpx.Term {
	switch s {
	case StatusActive:
		return httpx.Term("正常")
	case StatusNone:
		return httpx.Term("没有套餐")
	case StatusExpired:
		return httpx.Term("已过期")
	case StatusExhausted:
		return httpx.Term("流量用尽")
	case StatusBanned:
		return httpx.Term("已封禁")
	default:
		panic("未知用户状态：" + string(s))
	}
}

// CommissionMode 是邀请人的返佣方式。
type CommissionMode string

const (
	// CommissionSystem 使用系统设置中的规则
	CommissionSystem CommissionMode = "system"
	CommissionEvery  CommissionMode = "every"
	CommissionFirst  CommissionMode = "first"
)

func (m CommissionMode) valid() bool {
	switch m {
	case CommissionSystem, CommissionEvery, CommissionFirst:
		return true
	default:
		return false
	}
}

// StatusOf 的判断顺序与 statusSQL 一致。
func StatusOf(u *db.User, now time.Time) UserStatus {
	switch {
	case u.Banned:
		return StatusBanned
	case u.PlanID == nil:
		return StatusNone
	case u.ExpiredAt != nil && !u.ExpiredAt.After(now):
		return StatusExpired
	case u.Upload+u.Download >= u.TrafficLimit:
		return StatusExhausted
	default:
		return StatusActive
	}
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// emailPattern 返回匹配邮箱一部分的 LIKE 条件。邮箱列只含 ASCII，其他字符不可能匹配，
// 直接查询会触发字符集冲突，此时 ok 为 false。
func emailPattern(query string) (pattern string, ok bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	return "%" + likeEscaper.Replace(query) + "%", isVisibleASCII(query)
}

// Users 查询用户。
type Users struct {
	store   *store.Store
	tracker *online.Tracker
}

func NewUsers(s *store.Store, tracker *online.Tracker) *Users {
	return &Users{store: s, tracker: tracker}
}

// List 返回一页用户和总数。sort 是 userSorts 中的字段，前面加 - 表示降序，为空时按 ID 降序。
func (u *Users) List(ctx context.Context, f UserFilter, sort string, page httpx.Page) ([]db.UsersWithPlanRow, int64, error) {
	var devices map[int64]int
	key, desc := strings.CutPrefix(cmp.Or(sort, "-id"), "-")
	columns, ok := userSorts[key]
	if !ok {
		return nil, 0, httpx.Invalid("不支持的排序字段")
	}
	if f.usesOnline() || key == "online_devices" {
		devices = u.tracker.DeviceCounts()
	}
	where, err := f.sql(devices)
	if err != nil {
		return nil, 0, err
	}
	var total int64
	if err := u.store.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM user WHERE "+where.text, where.args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	from, args := "user", []any{}
	if key == "online_devices" {
		// 分组后的派生表会按 id 建立索引，直接关联 JSON_TABLE 则逐行比较
		from += ` LEFT JOIN (SELECT id, MAX(devices) AS devices
			FROM JSON_TABLE(?, '$[*]' COLUMNS (id BIGINT PATH '$[0]', devices INT PATH '$[1]')) reported
			GROUP BY id) online ON online.id = user.id`
		pairs := make([][2]int64, 0, len(devices))
		for id, n := range devices {
			pairs = append(pairs, [2]int64{id, int64(n)})
		}
		b, _ := json.Marshal(pairs)
		args = append(args, string(b))
	}
	// 末尾加上 ID，相同的值翻页时顺序不变
	order := strings.Join(append(slices.Clone(columns), "user.id"), ", ")
	if desc {
		order = strings.Join(append(slices.Clone(columns), "user.id"), " DESC, ") + " DESC"
	}
	args = append(append(args, where.args...), page.Limit, page.Offset)
	ids, err := queryIDs(ctx, u.store.DB, "SELECT user.id FROM "+from+" WHERE "+where.text+" ORDER BY "+order+" LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, err
	}
	rows, err := u.store.UsersWithPlan(ctx, ids)
	slices.SortFunc(rows, func(a, b db.UsersWithPlanRow) int {
		return slices.Index(ids, a.User.ID) - slices.Index(ids, b.User.ID)
	})
	return rows, total, err
}

// queryer 是连接池或事务。
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// queryIDs 执行只返回 ID 的查询。
func queryIDs(ctx context.Context, q queryer, query string, args ...any) ([]int64, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ScopeKind 是批量操作的范围，必须明确指定。
type ScopeKind string

const (
	ScopeAll ScopeKind = "all"
	// ScopeFilter 是符合筛选条件的全部用户
	ScopeFilter ScopeKind = "filter"
	// ScopeUsers 是指定的用户
	ScopeUsers ScopeKind = "users"
)

// UserScope 指定一批用户。
type UserScope struct {
	Scope   ScopeKind  `json:"scope"`
	Filter  UserFilter `json:"filter"`
	UserIDs []int64    `json:"user_ids"`
}

const maxScopeUsers = 1000

// normalize 校验范围并清除与范围无关的字段。
func (s *UserScope) normalize() error {
	switch s.Scope {
	case ScopeAll:
		s.Filter, s.UserIDs = UserFilter{}, nil
	case ScopeFilter:
		s.UserIDs = nil
		s.Filter.Query = strings.TrimSpace(s.Filter.Query)
		if s.Filter.empty() {
			return httpx.Invalid("请选择筛选条件")
		}
	case ScopeUsers:
		s.Filter = UserFilter{}
		slices.Sort(s.UserIDs)
		s.UserIDs = slices.Compact(s.UserIDs)
		if len(s.UserIDs) == 0 || len(s.UserIDs) > maxScopeUsers {
			return httpx.Invalidf("请选择 1 到 %d 个用户", maxScopeUsers)
		}
	default:
		return httpx.Invalid("请选择操作范围")
	}
	return nil
}

// where 返回范围对应的条件，s 必须已通过 normalize。
func (u *Users) where(s *UserScope) (sqlCondition, error) {
	switch s.Scope {
	case ScopeAll:
		return sqlTrue, nil
	case ScopeFilter:
		var devices map[int64]int
		if s.Filter.usesOnline() {
			devices = u.tracker.DeviceCounts()
		}
		return s.Filter.sql(devices)
	case ScopeUsers:
		return userIDsIn(s.UserIDs), nil
	default:
		return sqlFalse, httpx.Invalid("请选择操作范围")
	}
}

// mailExcludesBanned 表示群发时不含封禁的用户：范围既不是指定的用户，也没有指定封禁状态。
func (s *UserScope) mailExcludesBanned() bool {
	return s.Scope != ScopeUsers && !s.Filter.mentionsBanned()
}

// ScopeSummary 是一个范围内的用户数量。
type ScopeSummary struct {
	Total int64
	// Recipients 是群发时的收件人数
	Recipients int64
	// NoExpiry 是没有套餐也没有到期时间的用户，更换套餐时如果不指定到期时间，将长期有效
	NoExpiry int64
}

func (u *Users) Summary(ctx context.Context, scope UserScope) (out ScopeSummary, err error) {
	if err := scope.normalize(); err != nil {
		return out, err
	}
	where, err := u.where(&scope)
	if err != nil {
		return out, err
	}
	var banned int64
	err = u.store.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(user.banned), 0), COALESCE(SUM(user.plan_id IS NULL AND user.expired_at IS NULL), 0)
		FROM user WHERE `+where.text, where.args...).Scan(&out.Total, &banned, &out.NoExpiry)
	if out.Recipients = out.Total; scope.mailExcludesBanned() {
		out.Recipients -= banned
	}
	return out, err
}

// ids 返回范围内的全部用户，按 ID 升序。
func (u *Users) ids(ctx context.Context, where sqlCondition) ([]int64, error) {
	return queryIDs(ctx, u.store.DB, "SELECT user.id FROM user WHERE "+where.text+" ORDER BY user.id", where.args...)
}

// UserDetail 是一个用户的完整信息。
type UserDetail struct {
	db.UsersWithPlanRow
	// InviterEmail 在没有邀请人时为空
	InviterEmail string
	InviteeCount int64
}

func (u *Users) Get(ctx context.Context, id int64) (*UserDetail, error) {
	rows, err := u.store.UsersWithPlan(ctx, []int64{id})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, httpx.ErrNotFound
	}
	out := &UserDetail{UsersWithPlanRow: rows[0]}
	if out.User.InviterID != nil {
		inviter, err := u.store.UserByID(ctx, *out.User.InviterID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		out.InviterEmail = inviter.Email
	}
	out.InviteeCount, err = u.store.CountInvitees(ctx, &id)
	return out, err
}
