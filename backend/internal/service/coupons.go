package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// codeGuard 限制每个用户和访客 IP 输错券码、兑换码的次数，防止枚举。
type codeGuard struct {
	users    *ratelimit.Limiter
	visitors *ratelimit.Visitors
}

func newCodeGuard() codeGuard {
	// 同一节点出口的用户共用 IP，因此按 IP 的次数远多于按用户
	return codeGuard{ratelimit.New(20, 15*time.Minute), ratelimit.NewVisitors(300, 1000, 15*time.Minute)}
}

// try 执行使用了用户所填代码的操作，只有返回 invalid 时计入次数。
func (g codeGuard) try(userID int64, ip string, invalid error, fn func() error) error {
	key := strconv.FormatInt(userID, 10)
	if !g.visitors.Take(ip) {
		return httpx.ErrRateLimited
	}
	if !g.users.Take(key) {
		g.visitors.Refund(ip)
		return httpx.ErrRateLimited
	}
	err := fn()
	if !errors.Is(err, invalid) {
		g.visitors.Refund(ip)
		g.users.Refund(key)
	}
	return err
}

// newCode 返回 80 位随机数组成的券码，只含大写字母和数字 2 到 7。
func newCode() string { return rand.Text()[:16] }

type CouponType string

const (
	// CouponAmount 减免固定金额，CouponPercent 减免原价的百分比
	CouponAmount  CouponType = "amount"
	CouponPercent CouponType = "percent"
)

// discount 返回按原价计算的减免金额，单位分，向下取整。
func (t CouponType) discount(value, price int64) int64 {
	switch t {
	case CouponAmount:
		return min(value, price)
	case CouponPercent:
		return price * value / 100
	default:
		panic("未知优惠券类型：" + string(t))
	}
}

// Coupons 管理优惠券。
type Coupons struct {
	store *store.Store
}

func NewCoupons(s *store.Store) *Coupons { return &Coupons{s} }

type CouponInput struct {
	// Code 为空时随机生成
	Code string     `json:"code"`
	Name string     `json:"name"`
	Type CouponType `json:"type"`
	// Value 是减免的金额（分）或百分比
	Value   int64 `json:"value"`
	Enabled bool  `json:"enabled"`
	// 以下各项为 nil 或空时不限
	MaxUses    *int32          `json:"max_uses"`
	MaxPerUser *int32          `json:"max_per_user"`
	PlanIDs    billing.PlanIDs `json:"plan_ids"`
	Periods    billing.Periods `json:"periods"`
	StartsAt   *time.Time      `json:"starts_at"`
	EndsAt     *time.Time      `json:"ends_at"`
}

const maxCouponUses = 1_000_000_000

var couponCodePattern = regexp.MustCompile(`^[A-Z0-9_-]{4,32}$`)

// normalizeCode 使用户输入的券码与保存的一致，忽略大小写与空白。
func normalizeCode(s string) string { return strings.ToUpper(strings.Join(strings.Fields(s), "")) }

// normalize 校验并整理输入，kept 是修改前限定的套餐。
func (in *CouponInput) normalize(ctx context.Context, q *db.Queries, kept billing.PlanIDs) (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	if in.Code = normalizeCode(in.Code); in.Code != "" && !couponCodePattern.MatchString(in.Code) {
		return httpx.Invalid("券码应为 4 到 32 位字母、数字、下划线或连字符")
	}
	switch in.Type {
	case CouponAmount:
		if in.Value < 1 || in.Value > billing.MaxAmount {
			return httpx.Invalid("减免金额应大于 0 且不超过 1 亿元")
		}
	case CouponPercent:
		if err := inRange("减免比例", in.Value, 1, 100); err != nil {
			return err
		}
	default:
		return httpx.Invalid("优惠券类型不正确")
	}
	if err := firstError(
		optionalRange("总使用次数", in.MaxUses, maxCouponUses), optionalRange("每人使用次数", in.MaxPerUser, maxCouponUses),
		normalizeTimes(&in.StartsAt, &in.EndsAt),
	); err != nil {
		return err
	}
	for _, p := range in.Periods {
		if !p.Valid() {
			return httpx.Invalid("计费周期不正确")
		}
	}
	return firstError(requirePlans(ctx, q, in.PlanIDs, kept), keepPlanLimit(ctx, q, in.PlanIDs, kept))
}

// optionalRange 检查可以留空的次数、天数，最小为 1。
func optionalRange(label httpx.Term, v *int32, high int64) error {
	if v == nil {
		return nil
	}
	return inRange(label, int64(*v), 1, high)
}

// normalizeTimes 整理可以留空的开始与结束时间。
func normalizeTimes(from, to **time.Time) (err error) {
	if *from, err = normalizeExpiry(*from); err != nil {
		return err
	}
	if *to, err = normalizeExpiry(*to); err != nil {
		return err
	}
	if *from != nil && *to != nil && !(*to).After(**from) {
		return httpx.Invalid("结束时间应晚于开始时间")
	}
	return nil
}

// requirePlans 检查新增的限定套餐都存在。kept 是修改前限定的套餐，其中已删除的可以保留。
func requirePlans(ctx context.Context, q *db.Queries, ids, kept billing.PlanIDs) error {
	if len(ids) > 1000 {
		return httpx.Invalid("套餐不正确")
	}
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	ids = slices.DeleteFunc(ids, func(id int64) bool { return slices.Contains(kept, id) })
	if len(ids) == 0 {
		return nil
	}
	n, err := q.CountPlansIn(ctx, ids)
	if err == nil && n != int64(len(ids)) {
		return httpx.Invalid("套餐不存在")
	}
	return err
}

// keepPlanLimit 在限定的套餐 kept 都已删除时，不允许清空它们，否则会变成适用于全部套餐。
func keepPlanLimit(ctx context.Context, q *db.Queries, ids, kept billing.PlanIDs) error {
	if len(ids) > 0 || len(kept) == 0 {
		return nil
	}
	n, err := q.CountPlansIn(ctx, kept)
	if err == nil && n == 0 {
		return httpx.Invalid("限定的套餐都已删除，请选择其他套餐")
	}
	return err
}

func (in *CouponInput) params(code string) db.CreateCouponParams {
	return db.CreateCouponParams{
		Code: code, Name: in.Name, Type: string(in.Type), Value: in.Value, Enabled: in.Enabled, MaxUses: in.MaxUses,
		MaxPerUser: in.MaxPerUser, PlanIds: in.PlanIDs, Periods: in.Periods, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
	}
}

var errCodeTaken = httpx.Conflict("券码已被使用")

func (c *Coupons) Create(ctx context.Context, in CouponInput) (int64, error) {
	if err := in.normalize(ctx, c.store.Queries, nil); err != nil {
		return 0, err
	}
	if in.Code == "" {
		in.Code = newCode()
	}
	id, err := c.store.CreateCoupon(ctx, in.params(in.Code))
	if store.IsDuplicate(err) {
		return 0, errCodeTaken
	}
	return id, err
}

// Update 修改优惠券，券码不能为空。使用次数上限可以低于已使用的次数，此时不能再使用。
func (c *Coupons) Update(ctx context.Context, id int64, in CouponInput) error {
	old, err := c.store.CouponByID(ctx, id)
	if err != nil {
		return notFound(err)
	}
	if err := in.normalize(ctx, c.store.Queries, old.PlanIds); err != nil {
		return err
	}
	if in.Code == "" {
		return httpx.Invalidf("%s不能为空", httpx.Term("券码"))
	}
	err = affected(c.store.UpdateCoupon(ctx, db.UpdateCouponParams{
		Code: in.Code, Name: in.Name, Type: string(in.Type), Value: in.Value, Enabled: in.Enabled, MaxUses: in.MaxUses,
		MaxPerUser: in.MaxPerUser, PlanIds: in.PlanIDs, Periods: in.Periods, StartsAt: in.StartsAt, EndsAt: in.EndsAt, ID: id,
	}))
	if store.IsDuplicate(err) {
		return errCodeTaken
	}
	return err
}

func (c *Coupons) SetEnabled(ctx context.Context, id int64, enabled bool) error {
	return affected(c.store.SetCouponEnabled(ctx, db.SetCouponEnabledParams{Enabled: enabled, ID: id}))
}

// Delete 删除优惠券，已下的订单保留减免金额。
func (c *Coupons) Delete(ctx context.Context, id int64) error {
	return affected(c.store.DeleteCoupon(ctx, id))
}

// CouponStatus 由优惠券的开关、次数和有效期得出，按以下顺序判断。
type CouponStatus string

const (
	CouponDisabled  CouponStatus = "disabled"
	CouponUsed      CouponStatus = "used"
	CouponExpired   CouponStatus = "expired"
	CouponUpcoming  CouponStatus = "upcoming"
	CouponAvailable CouponStatus = "available"
)

// CouponFilter 的零值表示不限。
type CouponFilter struct {
	// Query 匹配名称和券码
	Query  string
	Type   CouponType
	Status CouponStatus
	// Sort 是字段名，以 - 开头表示降序，为空时按新建时间降序
	Sort string
}

func (c *Coupons) List(ctx context.Context, f CouponFilter, page httpx.Page) ([]db.ListCouponsRow, int64, error) {
	if f.Type != "" && f.Type != CouponAmount && f.Type != CouponPercent {
		return nil, 0, httpx.Invalid("优惠券类型不正确")
	}
	switch f.Status {
	case "", CouponDisabled, CouponUsed, CouponExpired, CouponUpcoming, CouponAvailable:
	default:
		return nil, 0, httpx.Invalid("优惠券状态不正确")
	}
	if !slices.Contains([]string{"", "name", "used_count", "ends_at", "created_at"}, strings.TrimPrefix(f.Sort, "-")) {
		return nil, 0, httpx.Invalid("排序字段不正确")
	}
	now := time.Now()
	params := db.CountCouponsParams{Now: &now, Pattern: likePattern(f.Query), Type: string(f.Type), Status: string(f.Status)}
	total, err := c.store.CountCoupons(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	rows, err := c.store.ListCoupons(ctx, db.ListCouponsParams{
		Now: params.Now, Pattern: params.Pattern, Type: params.Type, Status: params.Status, Sort: f.Sort, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// likePattern 返回匹配其中一部分的 LIKE 条件，没有内容时为空。
func likePattern(query string) string {
	if query = strings.TrimSpace(query); query == "" {
		return ""
	}
	return "%" + likeEscaper.Replace(query) + "%"
}

type GenerateCouponsInput struct {
	CouponInput
	RequestID RequestID `json:"request_id"`
	Count     int       `json:"count"`
}

// Generate 批量新建券码不同、其余相同的优惠券，返回写出 CSV 的函数。重复提交时返回同一批券码。
func (c *Coupons) Generate(ctx context.Context, operator Actor, in GenerateCouponsInput) (func(io.Writer, httpx.Translate) error, error) {
	if in.Count < 1 || in.Count > maxGenerate {
		return nil, httpx.Invalidf("数量应在 1 到 %d 之间", maxGenerate)
	}
	if in.Code != "" {
		return nil, httpx.Invalid("批量生成时不能指定券码")
	}
	if err := in.normalize(ctx, c.store.Queries, nil); err != nil {
		return nil, err
	}
	hash, err := in.RequestID.fingerprint(operator.UserID, in)
	if err != nil {
		return nil, err
	}
	codes := make([]string, in.Count)
	for i := range codes {
		codes[i] = newCode()
	}
	err = c.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		batchID, err := q.CreateCouponBatch(ctx, db.CreateCouponBatchParams{RequestID: string(in.RequestID), RequestHash: hash})
		if err != nil {
			return err
		}
		for _, code := range codes {
			params := in.params(code)
			params.BatchID = &batchID
			if _, err := q.CreateCoupon(ctx, params); err != nil {
				return err
			}
		}
		return nil
	})
	if store.IsDuplicate(err) {
		batch, err := c.store.CouponBatchByRequest(ctx, string(in.RequestID))
		if err != nil {
			return nil, err
		}
		if batch.RequestHash != hash {
			return nil, errRequestReused
		}
		if codes, err = c.store.CouponCodesOfBatch(ctx, &batch.ID); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	var plans []string
	if len(in.PlanIDs) > 0 {
		if plans, err = c.store.PlanNames(ctx, in.PlanIDs); err != nil {
			return nil, err
		}
	}
	return func(w io.Writer, translate httpx.Translate) error { return in.writeCSV(w, translate, codes, plans) }, nil
}

func (in *GenerateCouponsInput) writeCSV(w io.Writer, translate httpx.Translate, codes, plans []string) error {
	out, err := newCSV(w)
	if err != nil {
		return err
	}
	if err := out.row(
		translate(httpx.Term("券码")), translate(httpx.Term("名称")), translate(httpx.Term("减免")), translate(httpx.Term("开始时间")), translate(httpx.Term("结束时间")),
		translate(httpx.Term("总使用次数")), translate(httpx.Term("每人使用次数")), translate(httpx.Term("限定套餐")), translate(httpx.Term("限定周期")),
	); err != nil {
		return err
	}
	unlimited := translate(httpx.Term("不限"))
	count := func(n *int32) string {
		if n == nil {
			return unlimited
		}
		return strconv.Itoa(int(*n))
	}
	discount := strconv.FormatInt(in.Value, 10) + "%"
	if in.Type == CouponAmount {
		discount = csvMoney(in.Value)
	}
	periods := make([]string, len(in.Periods))
	for i, p := range in.Periods {
		periods[i] = translate(periodLabel(p))
	}
	for _, code := range codes {
		if err := out.row(
			code, in.Name, discount, csvTime(in.StartsAt, unlimited), csvTime(in.EndsAt, unlimited), count(in.MaxUses), count(in.MaxPerUser),
			csvList(plans, unlimited), csvList(periods, unlimited),
		); err != nil {
			return err
		}
	}
	return out.finish()
}

func csvList(items []string, empty string) string {
	if len(items) == 0 {
		return empty
	}
	return strings.Join(items, " / ")
}

// periodLabel 是计费周期在导出文件中的名称。
func periodLabel(p billing.Period) httpx.Term {
	switch p {
	case billing.Monthly:
		return httpx.Term("月付")
	case billing.Quarterly:
		return httpx.Term("季付")
	case billing.HalfYearly:
		return httpx.Term("半年付")
	case billing.Yearly:
		return httpx.Term("年付")
	case billing.TwoYearly:
		return httpx.Term("两年付")
	case billing.ThreeYearly:
		return httpx.Term("三年付")
	case billing.Onetime:
		return httpx.Term("长期有效")
	case billing.ResetTraffic:
		return httpx.Term("流量重置包")
	default:
		panic("未知计费周期：" + string(p))
	}
}

// errInvalidCoupon 不区分具体原因，避免透露某个券码是否存在。
var errInvalidCoupon = httpx.New(http.StatusBadRequest, "invalid_coupon", "优惠券不可用，请检查券码、有效期和适用的套餐与周期")

// useCoupon 锁定并校验优惠券，返回按原价减免的金额。用户必须已锁定，因此每人次数不会被并发超用；
// 优惠券的独占锁保持到事务结束，由 save 增加使用次数。
func (u *LockedUser) useCoupon(ctx context.Context, q *db.Queries, req OrderRequest, price int64, now time.Time) (*db.Coupon, int64, error) {
	code := normalizeCode(req.CouponCode)
	if !couponCodePattern.MatchString(code) {
		return nil, 0, errInvalidCoupon
	}
	coupon, err := q.LockCouponByCode(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, errInvalidCoupon
	}
	if err != nil {
		return nil, 0, err
	}
	if coupon.MaxPerUser != nil {
		uses, err := q.CountCouponUses(ctx, db.CountCouponUsesParams{UserID: &u.ID, CouponID: &coupon.ID})
		if err != nil {
			return nil, 0, err
		}
		if uses >= int64(*coupon.MaxPerUser) {
			return nil, 0, httpx.New(http.StatusBadRequest, "invalid_coupon", "你使用该优惠券的次数已达上限")
		}
	}
	discount := CouponType(coupon.Type).discount(coupon.Value, price)
	if !coupon.Enabled || coupon.MaxUses != nil && coupon.UsedCount >= *coupon.MaxUses ||
		coupon.StartsAt != nil && now.Before(*coupon.StartsAt) || coupon.EndsAt != nil && now.After(*coupon.EndsAt) ||
		!coupon.PlanIds.Allows(req.PlanID) || len(coupon.Periods) > 0 && !slices.Contains(coupon.Periods, req.Period) || discount == 0 {
		return nil, 0, errInvalidCoupon
	}
	return &coupon, discount, nil
}
