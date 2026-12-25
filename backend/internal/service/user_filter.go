package service

import (
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/httpx"
)

// UserFilter 筛选用户。Query、PlanID、Status 始终同时满足，Conditions 之间的关系由 Match 决定。
type UserFilter struct {
	Query      string
	PlanID     *int64
	Status     UserStatus
	Match      ConditionMatch
	Conditions []UserCondition
}

func (f *UserFilter) empty() bool {
	return f.Query == "" && f.PlanID == nil && f.Status == "" && len(f.Conditions) == 0
}

// mentionsBanned 表示条件中指定了封禁状态。
func (f *UserFilter) mentionsBanned() bool {
	return f.Status != "" || slices.ContainsFunc(f.Conditions, func(c UserCondition) bool {
		return c.Field == "status" || c.Field == "banned"
	})
}

// usesOnline 表示条件依赖内存中的在线状态，结果随时变化。
func (f *UserFilter) usesOnline() bool {
	return slices.ContainsFunc(f.Conditions, func(c UserCondition) bool {
		kind := userFields[c.Field].kind
		return kind == fieldOnline || kind == fieldDevices
	})
}

// ConditionMatch 是多个条件之间的关系，为空时按 MatchAll 处理。
type ConditionMatch string

const (
	MatchAll ConditionMatch = "all"
	MatchAny ConditionMatch = "any"
)

// UserCondition 是一个筛选条件。Value 的类型由字段决定：文字、整数、布尔或 RFC 3339 时间，
// OpEmpty、OpNotEmpty 没有值。
type UserCondition struct {
	Field string          `json:"field"`
	Op    ConditionOp     `json:"op"`
	Value json.RawMessage `json:"value,omitempty"`
}

type ConditionOp string

const (
	OpEqual       ConditionOp = "eq"
	OpNotEqual    ConditionOp = "ne"
	OpGreater     ConditionOp = "gt"
	OpAtLeast     ConditionOp = "gte"
	OpLess        ConditionOp = "lt"
	OpAtMost      ConditionOp = "lte"
	OpContains    ConditionOp = "contains"
	OpNotContains ConditionOp = "not_contains"
	// OpOnDay 的值是一天开始的时间，匹配之后的 24 小时
	OpOnDay    ConditionOp = "on_day"
	OpEmpty    ConditionOp = "empty"
	OpNotEmpty ConditionOp = "not_empty"
)

// negations 是否定的操作符及其对应的肯定形式。
var negations = map[ConditionOp]ConditionOp{OpNotEqual: OpEqual, OpNotContains: OpContains, OpNotEmpty: OpEmpty}

// comparisons 是操作符对应的 SQL 运算符。
var comparisons = map[ConditionOp]string{OpEqual: "=", OpGreater: ">", OpAtLeast: ">=", OpLess: "<", OpAtMost: "<="}

type fieldKind int

const (
	// fieldText 是可以包含任意字符的文字
	fieldText fieldKind = iota + 1
	// fieldEmail 的列只含 ASCII，用其他字符比较会触发字符集冲突
	fieldEmail
	// fieldSecret 只能完整匹配，不能逐位探测
	fieldSecret
	fieldNumber
	fieldTime
	fieldBool
	fieldStatus
	// fieldID 引用其他记录，比较大小没有意义
	fieldID
	// fieldOnline、fieldDevices 来自内存中的在线状态
	fieldOnline
	fieldDevices
)

// ops 返回可用的肯定形式的操作符，不含 OpEmpty。
func (k fieldKind) ops() []ConditionOp {
	switch k {
	case fieldText, fieldEmail:
		return []ConditionOp{OpContains, OpEqual}
	case fieldSecret, fieldBool, fieldStatus, fieldID, fieldOnline:
		return []ConditionOp{OpEqual}
	case fieldNumber, fieldDevices:
		return []ConditionOp{OpEqual, OpGreater, OpAtLeast, OpLess, OpAtMost}
	case fieldTime:
		return []ConditionOp{OpGreater, OpAtLeast, OpLess, OpAtMost, OpOnDay}
	default:
		panic("未知字段类型")
	}
}

type userField struct {
	kind fieldKind
	// expr 是比较的列或表达式
	expr string
	// within 不为空时，条件写在其中 %s 的位置
	within string
	// empty 是「为空」的条件，没有时字段不支持 OpEmpty
	empty string
}

// statusSQL 的判断顺序与 StatusOf 一致。
const statusSQL = `CASE WHEN user.banned THEN 'banned' WHEN user.plan_id IS NULL THEN 'none'
	WHEN user.expired_at <= UTC_TIMESTAMP() THEN 'expired'
	WHEN user.upload + user.download >= user.traffic_limit THEN 'exhausted' ELSE 'active' END`

// userFields 是可以筛选的全部字段。SQL 只来自这里的常量，客户端提交的内容一律作为参数。
var userFields = map[string]userField{
	"id":                 {kind: fieldNumber, expr: "user.id"},
	"email":              {kind: fieldEmail, expr: "user.email"},
	"remarks":            {kind: fieldText, expr: "user.remarks", empty: "user.remarks = ''"},
	"uuid":               {kind: fieldSecret, expr: "user.uuid"},
	"subscribe_token":    {kind: fieldSecret, expr: "user.subscribe_token"},
	"plan_id":            {kind: fieldID, expr: "user.plan_id", empty: "user.plan_id IS NULL"},
	"group_id":           {kind: fieldID, expr: "plan.group_id", within: "user.plan_id IN (SELECT plan.id FROM plan WHERE %s)"},
	"status":             {kind: fieldStatus, expr: statusSQL},
	"banned":             {kind: fieldBool, expr: "user.banned"},
	"is_admin":           {kind: fieldBool, expr: "user.is_admin"},
	"traffic_limit":      {kind: fieldNumber, expr: "user.traffic_limit"},
	"traffic_used":       {kind: fieldNumber, expr: "(user.upload + user.download)"},
	"traffic_left":       {kind: fieldNumber, expr: "GREATEST(user.traffic_limit - user.upload - user.download, 0)"},
	"balance":            {kind: fieldNumber, expr: "user.balance"},
	"commission_balance": {kind: fieldNumber, expr: "user.commission_balance"},
	"inviter_id":         {kind: fieldID, expr: "user.inviter_id", empty: "user.inviter_id IS NULL"},
	"inviter_email":      {kind: fieldEmail, expr: "inviter.email", within: "user.inviter_id IN (SELECT inviter.id FROM user inviter WHERE %s)"},
	"telegram_id":        {kind: fieldID, expr: "user.telegram_id", empty: "user.telegram_id IS NULL"},
	"expired_at":         {kind: fieldTime, expr: "user.expired_at", empty: "user.expired_at IS NULL"},
	"created_at":         {kind: fieldTime, expr: "user.created_at"},
	"last_login_at":      {kind: fieldTime, expr: "user.last_login_at", empty: "user.last_login_at IS NULL"},
	"last_online_at":     {kind: fieldTime, expr: "user.last_online_at", empty: "user.last_online_at IS NULL"},
	"online":             {kind: fieldOnline},
	"online_devices":     {kind: fieldDevices},
}

// userSorts 是可以排序的字段。没有到期时间表示长期有效，排在最晚。
var userSorts = map[string][]string{
	"id":                 nil,
	"email":              {"user.email"},
	"traffic_used":       {"user.upload + user.download"},
	"traffic_limit":      {"user.traffic_limit"},
	"expired_at":         {"user.expired_at IS NULL", "user.expired_at"},
	"balance":            {"user.balance"},
	"commission_balance": {"user.commission_balance"},
	"created_at":         {"user.created_at"},
	"last_login_at":      {"user.last_login_at"},
	"last_online_at":     {"user.last_online_at"},
	"online_devices":     {"online.devices"},
}

const maxUserConditions = 20

// sqlCondition 是一段 WHERE 条件及其参数。
type sqlCondition struct {
	text string
	args []any
}

var (
	sqlTrue  = sqlCondition{text: "TRUE"}
	sqlFalse = sqlCondition{text: "FALSE"}
)

// not 把结果为 NULL 的行也算作不满足原条件。
func (c sqlCondition) not() sqlCondition {
	return sqlCondition{"(" + c.text + ") IS NOT TRUE", c.args}
}

// joinConditions 用 operator（AND 或 OR）连接至少一个条件。
func joinConditions(operator string, conditions []sqlCondition) sqlCondition {
	texts, args := make([]string, len(conditions)), []any{}
	for i, c := range conditions {
		texts[i] = "(" + c.text + ")"
		args = append(args, c.args...)
	}
	return sqlCondition{strings.Join(texts, " "+operator+" "), args}
}

// userIDsIn 用一个 JSON 参数传递全部 ID，数量不受占位符限制。
func userIDsIn(ids []int64) sqlCondition {
	b, _ := json.Marshal(orEmpty(ids))
	return sqlCondition{"user.id IN (SELECT picked.id FROM JSON_TABLE(?, '$[*]' COLUMNS (id BIGINT PATH '$')) picked)", []any{string(b)}}
}

// sql 返回筛选条件，devices 是在线用户的设备数。
func (f *UserFilter) sql(devices map[int64]int) (sqlCondition, error) {
	required := []sqlCondition{sqlTrue}
	if f.Query != "" {
		pattern, ok := emailPattern(f.Query)
		if !ok {
			return sqlFalse, nil
		}
		required = append(required, sqlCondition{"user.email LIKE ?", []any{pattern}})
	}
	if f.PlanID != nil {
		required = append(required, sqlCondition{"user.plan_id = ?", []any{*f.PlanID}})
	}
	if f.Status != "" {
		if !f.Status.valid() {
			return sqlFalse, httpx.Invalid("用户状态不正确")
		}
		required = append(required, sqlCondition{statusSQL + " = ?", []any{string(f.Status)}})
	}
	if len(f.Conditions) == 0 {
		return joinConditions("AND", required), nil
	}
	if len(f.Conditions) > maxUserConditions {
		return sqlFalse, httpx.Invalidf("筛选条件最多 %d 个", maxUserConditions)
	}
	operator := map[ConditionMatch]string{MatchAll: "AND", MatchAny: "OR"}[cmp.Or(f.Match, MatchAll)]
	if operator == "" {
		return sqlFalse, httpx.Invalid("筛选条件不正确")
	}
	conditions := make([]sqlCondition, len(f.Conditions))
	for i, c := range f.Conditions {
		var err error
		if conditions[i], err = c.sql(devices); err != nil {
			return sqlFalse, err
		}
	}
	return joinConditions("AND", append(required, joinConditions(operator, conditions))), nil
}

func (c UserCondition) sql(devices map[int64]int) (sqlCondition, error) {
	field, ok := userFields[c.Field]
	if !ok {
		return sqlFalse, httpx.Invalid("不支持的筛选字段")
	}
	op, negated := negations[c.Op]
	if !negated {
		op = c.Op
	}
	var out sqlCondition
	switch {
	case op == OpEmpty && field.empty != "":
		if len(c.Value) != 0 && string(c.Value) != "null" {
			return sqlFalse, errConditionValue
		}
		out = sqlCondition{text: field.empty}
	case slices.Contains(field.kind.ops(), op):
		var err error
		if out, err = field.compare(op, c.Value, devices); err != nil {
			return sqlFalse, err
		}
		if field.within != "" {
			out.text = strings.Replace(field.within, "%s", out.text, 1)
		}
	default:
		return sqlFalse, httpx.Invalid("该字段不支持所选的比较方式")
	}
	if negated {
		out = out.not()
	}
	return out, nil
}

var errConditionValue = httpx.Invalid("筛选条件的值不正确")

// conditionValue 解析条件的值，类型不符或缺少时返回错误。
func conditionValue[T any](raw json.RawMessage) (T, error) {
	var v *T
	if err := json.Unmarshal(raw, &v); err != nil || v == nil {
		return *new(T), errConditionValue
	}
	return *v, nil
}

func (f userField) compare(op ConditionOp, raw json.RawMessage, devices map[int64]int) (sqlCondition, error) {
	compare := func(value any) sqlCondition { return sqlCondition{f.expr + " " + comparisons[op] + " ?", []any{value}} }
	switch f.kind {
	case fieldText, fieldEmail, fieldSecret:
		s, err := conditionValue[string](raw)
		if s = strings.TrimSpace(s); err != nil || s == "" || utf8.RuneCountInString(s) > 500 {
			return sqlFalse, errConditionValue
		}
		if f.kind != fieldText {
			if s = strings.ToLower(s); f.kind == fieldEmail && op == OpEqual {
				if email, err := normalizeEmail(s); err == nil {
					s = email
				}
			}
			if !isVisibleASCII(s) {
				return sqlFalse, nil
			}
		}
		if op == OpContains {
			return sqlCondition{f.expr + " LIKE ?", []any{"%" + likeEscaper.Replace(s) + "%"}}, nil
		}
		return compare(s), nil
	case fieldNumber, fieldID:
		n, err := conditionValue[int64](raw)
		return compare(n), err
	case fieldTime:
		t, err := conditionValue[time.Time](raw)
		if err != nil || t.UTC().Year() < 1970 || t.UTC().Year() > 9998 {
			return sqlFalse, errConditionValue
		}
		if op == OpOnDay {
			return sqlCondition{f.expr + " >= ? AND " + f.expr + " < ?", []any{t.UTC(), t.UTC().Add(24 * time.Hour)}}, nil
		}
		return compare(t.UTC()), nil
	case fieldBool:
		b, err := conditionValue[bool](raw)
		return compare(b), err
	case fieldStatus:
		status, err := conditionValue[UserStatus](raw)
		if err != nil || !status.valid() {
			return sqlFalse, errConditionValue
		}
		return compare(string(status)), nil
	case fieldOnline:
		online, err := conditionValue[bool](raw)
		if online {
			return devicesSQL(devices, OpGreater, 0), err
		}
		return devicesSQL(devices, OpEqual, 0), err
	case fieldDevices:
		n, err := conditionValue[int64](raw)
		return devicesSQL(devices, op, n), err
	default:
		panic("未知字段类型")
	}
}

// devicesSQL 比较在线设备数。不在 devices 中的用户设备数为 0，因此只列出与它们结果不同的用户。
func devicesSQL(devices map[int64]int, op ConditionOp, n int64) sqlCondition {
	matches := func(count int64) bool {
		switch op {
		case OpEqual:
			return count == n
		case OpGreater:
			return count > n
		case OpAtLeast:
			return count >= n
		case OpLess:
			return count < n
		case OpAtMost:
			return count <= n
		case OpNotEqual, OpContains, OpNotContains, OpOnDay, OpEmpty, OpNotEmpty:
			panic("设备数不支持的比较方式：" + string(op))
		default:
			panic("未知比较方式：" + string(op))
		}
	}
	offline := matches(0)
	var different []int64
	for id, count := range devices {
		if matches(int64(count)) != offline {
			different = append(different, id)
		}
	}
	slices.Sort(different)
	if offline {
		return userIDsIn(different).not()
	}
	return userIDsIn(different)
}
