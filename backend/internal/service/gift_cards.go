package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type GiftType string

const (
	GiftGeneral GiftType = "general"
	// GiftPlan 赠送套餐
	GiftPlan GiftType = "plan"
	// GiftMystery 从奖励池中随机抽取一项
	GiftMystery GiftType = "mystery"
)

func (t GiftType) label() httpx.Term {
	switch t {
	case GiftGeneral:
		return httpx.Term("通用")
	case GiftPlan:
		return httpx.Term("赠送套餐")
	case GiftMystery:
		return httpx.Term("随机奖励")
	default:
		panic("未知礼品卡类型：" + string(t))
	}
}

// GiftCards 管理礼品卡，并为用户兑换。
type GiftCards struct {
	store    *store.Store
	settings *SettingsStore
	resets   *Resets
	guard    codeGuard
}

func NewGiftCards(s *store.Store, settings *SettingsStore, resets *Resets) *GiftCards {
	return &GiftCards{s, settings, resets, newCodeGuard()}
}

type GiftTemplateInput struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Type        GiftType `json:"type"`
	Enabled     bool     `json:"enabled"`
	// PlanID、PlanDays 只用于赠送套餐，PlanDays 为 nil 表示长期有效
	PlanID   *int64             `json:"plan_id"`
	PlanDays *int32             `json:"plan_days"`
	Reward   billing.GiftReward `json:"reward"`
	Pool     billing.GiftPool   `json:"pool"`
	Rules    billing.GiftRules  `json:"rules"`
	// Sort 小的排在前面
	Sort int32 `json:"sort"`
	// 以下在用户兑换时显示，为空表示没有。ThemeColor 为空时使用站点的主题色
	IconURL       string     `json:"icon_url"`
	BackgroundURL string     `json:"background_url"`
	ThemeColor    ThemeColor `json:"theme_color"`
}

const (
	maxGiftDays    = 3650
	maxGiftTraffic = 1 << 50
	maxGiftPool    = 20
	maxGiftWeight  = 10_000
)

func normalizeReward(r billing.GiftReward) error {
	if r.Balance < 0 || r.Balance > billing.MaxAmount {
		return httpx.Invalid("金额应在 0 到 1 亿元之间")
	}
	if r.Traffic < 0 || r.Traffic > maxGiftTraffic {
		return httpx.Invalid("赠送的流量不正确")
	}
	return firstError(inRange("延长天数", int64(r.Days), 0, maxGiftDays), inRange("增加设备数", int64(r.Devices), 0, 1000))
}

// normalize 校验并整理输入，old 是修改前的条件，新建时为零值。
func (in *GiftTemplateInput) normalize(ctx context.Context, q *db.Queries, old billing.GiftRules) (err error) {
	if in.Name, err = normalizeName(in.Name); err != nil {
		return err
	}
	if err := firstError(
		normalizeText("说明", &in.Description, 500), normalizeReward(in.Reward), inRange("排序", int64(in.Sort), 0, 1_000_000),
		normalizeImageURL("图标地址", &in.IconURL), normalizeImageURL("背景图", &in.BackgroundURL),
	); err != nil {
		return err
	}
	// 默认主题没有自己的颜色，放在其他主题的页面里不起作用
	if in.ThemeColor != "" && (in.ThemeColor == ThemeDefault || !in.ThemeColor.valid()) {
		return httpx.Invalid("主题色不正确")
	}
	if len(in.Pool) > maxGiftPool {
		return httpx.Invalidf("随机奖励最多 %d 项", maxGiftPool)
	}
	for _, item := range in.Pool {
		if err := firstError(normalizeReward(item.GiftReward), inRange("权重", int64(item.Weight), 1, maxGiftWeight)); err != nil {
			return err
		}
		if item.GiftReward == (billing.GiftReward{}) {
			return httpx.Invalid("每项随机奖励至少填写一种")
		}
	}
	switch in.Type {
	case GiftGeneral:
		if in.PlanID != nil || len(in.Pool) > 0 {
			return httpx.Invalid("通用礼品卡不能包含套餐或随机奖励")
		}
		if in.Reward == (billing.GiftReward{}) {
			return httpx.Invalid("请至少填写一种奖励")
		}
	case GiftPlan:
		if in.PlanID == nil {
			return httpx.Invalid("请选择赠送的套餐")
		}
		if len(in.Pool) > 0 || in.Reward.Days > 0 || in.Reward.ResetTraffic || len(in.Rules.PlanIDs) > 0 {
			return httpx.Invalid("套餐礼品卡不能包含随机奖励、延长天数、重置流量，也不能限定套餐")
		}
		if err := optionalRange("套餐天数", in.PlanDays, maxGiftDays); err != nil {
			return err
		}
	case GiftMystery:
		if in.PlanID != nil {
			return httpx.Invalid("随机礼品卡不能包含套餐")
		}
		if len(in.Pool) == 0 {
			return httpx.Invalid("请至少添加一项随机奖励")
		}
	default:
		return httpx.Invalid("礼品卡类型不正确")
	}
	if in.PlanID == nil {
		in.PlanDays = nil
		return in.normalizeRules(ctx, q, old)
	}
	plan, err := q.PlanByID(ctx, *in.PlanID)
	if err != nil {
		return missingPlan(err)
	}
	if plan.DeviceLimit == nil && in.Reward.Devices > 0 {
		return httpx.Invalid("赠送的套餐不限设备数，不能再增加设备数")
	}
	return in.normalizeRules(ctx, q, old)
}

func (in *GiftTemplateInput) normalizeRules(ctx context.Context, q *db.Queries, old billing.GiftRules) error {
	r := &in.Rules
	if r.BonusPercent == nil {
		r.BonusFrom, r.BonusTo = nil, nil
	} else if err := inRange("节日奖励比例", int64(*r.BonusPercent), 101, 1000); err != nil {
		return err
	}
	return firstError(
		optionalRange("注册天数", r.NewUserDays, maxGiftDays), optionalRange("每人兑换次数", r.MaxPerUser, maxCouponUses),
		optionalRange("间隔小时数", r.CooldownHours, 24*365), inRange("邀请人奖励比例", int64(r.InviterPercent), 0, 100),
		normalizeTimes(&r.BonusFrom, &r.BonusTo), requirePlans(ctx, q, r.PlanIDs, old.PlanIDs),
		requirePlans(ctx, q, r.ExcludedPlanIDs, old.ExcludedPlanIDs), keepPlanLimit(ctx, q, r.PlanIDs, old.PlanIDs),
	)
}

func (g *GiftCards) CreateTemplate(ctx context.Context, in GiftTemplateInput) (int64, error) {
	if err := in.normalize(ctx, g.store.Queries, billing.GiftRules{}); err != nil {
		return 0, err
	}
	id, err := g.store.CreateGiftTemplate(ctx, db.CreateGiftTemplateParams{
		Name: in.Name, Description: in.Description, Type: string(in.Type), Enabled: in.Enabled, PlanID: in.PlanID, PlanDays: in.PlanDays,
		Reward: in.Reward, Pool: in.Pool, Rules: in.Rules, Sort: in.Sort, IconUrl: in.IconURL, BackgroundUrl: in.BackgroundURL,
		ThemeColor: string(in.ThemeColor),
	})
	if store.IsMissingReference(err) {
		return 0, missingPlan(sql.ErrNoRows)
	}
	return id, err
}

// UpdateTemplate 修改模板，已生成但未使用的兑换码随之改变。
func (g *GiftCards) UpdateTemplate(ctx context.Context, id int64, in GiftTemplateInput) error {
	old, err := g.store.GiftTemplateByID(ctx, id)
	if err != nil {
		return notFound(err)
	}
	if err := in.normalize(ctx, g.store.Queries, old.Rules); err != nil {
		return err
	}
	return g.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		// 外键检查会锁定套餐，先锁定它以符合加锁顺序
		if in.PlanID != nil {
			if _, err := q.SharePlan(ctx, *in.PlanID); err != nil {
				return missingPlan(err)
			}
		}
		return affected(q.UpdateGiftTemplate(ctx, db.UpdateGiftTemplateParams{
			Name: in.Name, Description: in.Description, Type: string(in.Type), Enabled: in.Enabled, PlanID: in.PlanID, PlanDays: in.PlanDays,
			Reward: in.Reward, Pool: in.Pool, Rules: in.Rules, Sort: in.Sort, IconUrl: in.IconURL, BackgroundUrl: in.BackgroundURL,
			ThemeColor: string(in.ThemeColor), ID: id,
		}))
	})
}

func (g *GiftCards) SetTemplateEnabled(ctx context.Context, id int64, enabled bool) error {
	return affected(g.store.SetGiftTemplateEnabled(ctx, db.SetGiftTemplateEnabledParams{Enabled: enabled, ID: id}))
}

func (g *GiftCards) DeleteTemplate(ctx context.Context, id int64) error {
	err := affected(g.store.DeleteGiftTemplate(ctx, id))
	if store.IsReferenced(err) {
		return httpx.Conflict("该模板已生成兑换码，不能删除，可以停用")
	}
	return err
}

// GiftTemplateFilter 的零值表示不限。
type GiftTemplateFilter struct {
	// Query 匹配名称的一部分
	Query   string
	Type    GiftType
	Enabled *bool
}

func (g *GiftCards) Templates(ctx context.Context, f GiftTemplateFilter, page httpx.Page) ([]db.ListGiftTemplatesRow, int64, error) {
	switch f.Type {
	case "", GiftGeneral, GiftPlan, GiftMystery:
	default:
		return nil, 0, httpx.Invalid("礼品卡类型不正确")
	}
	params := db.CountGiftTemplatesParams{Pattern: likePattern(f.Query), Type: string(f.Type)}
	if f.Enabled != nil {
		params.Enabled = sql.NullBool{Bool: *f.Enabled, Valid: true}
	}
	total, err := g.store.CountGiftTemplates(ctx, params)
	if err != nil {
		return nil, 0, err
	}
	rows, err := g.store.ListGiftTemplates(ctx, db.ListGiftTemplatesParams{
		Pattern: params.Pattern, Type: params.Type, Enabled: params.Enabled, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// TemplateOptions 返回全部模板的名称，用于下拉框。
func (g *GiftCards) TemplateOptions(ctx context.Context) ([]db.GiftTemplateOptionsRow, error) {
	return g.store.GiftTemplateOptions(ctx)
}

// GenerateGiftCodesInput 描述要生成的一批兑换码。
type GenerateGiftCodesInput struct {
	RequestID  RequestID `json:"request_id"`
	TemplateID int64     `json:"template_id"`
	Count      int       `json:"count"`
	// Prefix 加在随机部分前面，可以为空
	Prefix string `json:"prefix"`
	// MaxUses 是每个兑换码可供多少人使用
	MaxUses   int32      `json:"max_uses"`
	ExpiresAt *time.Time `json:"expires_at"`
}

const maxGiftCodes = 10_000

var (
	giftPrefixPattern = regexp.MustCompile(`^[A-Z0-9]{0,10}$`)
	// 生成的兑换码为 16 到 26 位，从旧面板导入的可以是 8 到 32 位
	giftCodePattern = regexp.MustCompile(`^[A-Z0-9]{8,32}$`)
)

func (in *GenerateGiftCodesInput) normalize() (err error) {
	if in.Prefix = normalizeCode(in.Prefix); !giftPrefixPattern.MatchString(in.Prefix) {
		return httpx.Invalid("前缀只能包含字母和数字，最多 10 位")
	}
	if err := firstError(
		inRange("数量", int64(in.Count), 1, maxGiftCodes), inRange("可用次数", int64(in.MaxUses), 1, maxGiftCodeUses),
	); err != nil {
		return err
	}
	in.ExpiresAt, err = normalizeExpiry(in.ExpiresAt)
	return err
}

const maxGiftCodeUses = 1_000_000

// Generate 生成一批兑换码并返回批次 ID，重复提交时返回已有的批次。
func (g *GiftCards) Generate(ctx context.Context, operator Actor, in GenerateGiftCodesInput) (batchID int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	hash, err := in.RequestID.fingerprint(operator.UserID, in)
	if err != nil {
		return 0, err
	}
	err = g.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
		template, err := q.ShareGiftTemplate(ctx, in.TemplateID)
		if errors.Is(err, sql.ErrNoRows) {
			return httpx.Invalid("模板不存在")
		}
		if err != nil {
			return err
		}
		if !template.Enabled {
			return httpx.Conflict("模板已停用，请先启用")
		}
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		batchID, err = q.CreateGiftBatch(ctx, db.CreateGiftBatchParams{
			TemplateID: in.TemplateID, RequestID: string(in.RequestID), RequestHash: hash,
		})
		if err != nil {
			return err
		}
		for remaining := in.Count; remaining > 0; remaining -= batchSize {
			rows := newBatch(min(remaining, batchSize), 5)
			for range min(remaining, batchSize) {
				rows.add(in.Prefix+newCode(), in.TemplateID, batchID, in.MaxUses, in.ExpiresAt)
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO gift_card_code (code, template_id, batch_id, max_uses, expires_at) VALUES `+rows.rows(), rows.args...)
			if err != nil {
				return err
			}
		}
		return nil
	})
	if store.IsDuplicate(err) {
		existing, err := g.store.GiftBatchByRequest(ctx, string(in.RequestID))
		if err != nil {
			return 0, err
		}
		if existing.RequestHash != hash {
			return 0, errRequestReused
		}
		return existing.ID, nil
	}
	return batchID, err
}

// GiftCodeStatus 由兑换码的开关、次数和过期时间得出，按以下顺序判断。
type GiftCodeStatus string

const (
	GiftCodeDisabled  GiftCodeStatus = "disabled"
	GiftCodeUsed      GiftCodeStatus = "used"
	GiftCodeExpired   GiftCodeStatus = "expired"
	GiftCodeAvailable GiftCodeStatus = "available"
)

func (s GiftCodeStatus) label() httpx.Term {
	switch s {
	case GiftCodeDisabled:
		return httpx.Term("已停用")
	case GiftCodeUsed:
		return httpx.Term("已用完")
	case GiftCodeExpired:
		return httpx.Term("已过期")
	case GiftCodeAvailable:
		return httpx.Term("可使用")
	default:
		return httpx.Term(s)
	}
}

// GiftCodeFilter 的零值表示不限。
type GiftCodeFilter struct {
	// Query 匹配兑换码的一部分
	Query               string
	TemplateID, BatchID *int64
	Status              GiftCodeStatus
}

// params 返回查询参数，条件不可能匹配任何记录时 ok 为 false。
func (f *GiftCodeFilter) params() (p db.ListGiftCodesParams, ok bool, err error) {
	switch f.Status {
	case "", GiftCodeDisabled, GiftCodeUsed, GiftCodeExpired, GiftCodeAvailable:
	default:
		return p, false, httpx.Invalid("兑换码状态不正确")
	}
	code := normalizeCode(f.Query)
	return db.ListGiftCodesParams{
		TemplateID: f.TemplateID, BatchID: f.BatchID, Pattern: likePattern(code), Status: string(f.Status),
	}, isVisibleASCII(code), nil
}

// GiftCode 是一个兑换码及其最近一次使用，没有使用过时 Last 为 nil。
type GiftCode struct {
	db.ListGiftCodesRow
	Template db.GiftCardTemplate
	Last     *db.LastGiftUsagesRow

	planName string
}

// GiftContent 是兑换码的奖励。
type GiftContent struct {
	Reward billing.GiftReward
	// PlanName 为空表示没有赠送套餐
	PlanName string
	PlanDays *int32
	// Random 是奖励池的项数，兑换时得到其中一项
	Random int
}

// Content 返回兑换可以得到的奖励。仅供一人使用的兑换码使用后，返回实际得到的奖励：随机奖励、节日比例和之后修改的模板都使两者不同。
func (c *GiftCode) Content() GiftContent {
	if c.GiftCardCode.MaxUses == 1 && c.Last != nil {
		u := &c.Last.GiftCardUsage
		return GiftContent{Reward: u.Reward, PlanName: u.PlanName, PlanDays: u.PlanDays}
	}
	return GiftContent{c.Template.Reward, c.planName, c.Template.PlanDays, len(c.Template.Pool)}
}

// cell 是导出文件中的奖励，每项以名称开头，因此不会被当作公式。
func (c GiftContent) cell(translate httpx.Translate) string {
	var items []string
	add := func(name httpx.Term, value string) {
		items = append(items, strings.TrimSpace(translate(name)+" "+value))
	}
	if c.PlanName != "" {
		add(httpx.Term("套餐"), c.PlanName)
		if c.PlanDays == nil {
			add(httpx.Term("长期有效"), "")
		} else {
			add(httpx.Term("套餐天数"), strconv.Itoa(int(*c.PlanDays)))
		}
	}
	if c.Reward.Balance > 0 {
		add(httpx.Term("余额"), csvMoney(c.Reward.Balance))
	}
	if c.Reward.Traffic > 0 {
		add(httpx.Term("流量（GB）"), csvGigabytes(c.Reward.Traffic))
	}
	if c.Reward.Days > 0 {
		add(httpx.Term("延长天数"), strconv.Itoa(int(c.Reward.Days)))
	}
	if c.Reward.Devices > 0 {
		add(httpx.Term("增加设备数"), strconv.Itoa(int(c.Reward.Devices)))
	}
	if c.Reward.ResetTraffic {
		add(httpx.Term("清零已用流量"), "")
	}
	if c.Random > 0 {
		add(httpx.Term("随机奖励（项）"), strconv.Itoa(c.Random))
	}
	return csvList(items, "")
}

// codes 查询兑换码，以及它们的模板和最近一次使用。
func (g *GiftCards) codes(ctx context.Context, p db.ListGiftCodesParams) ([]GiftCode, error) {
	rows, err := g.store.ListGiftCodes(ctx, p)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	ids, templateIDs := make([]int64, len(rows)), make([]int64, len(rows))
	for i := range rows {
		ids[i], templateIDs[i] = rows[i].GiftCardCode.ID, rows[i].GiftCardCode.TemplateID
	}
	slices.Sort(templateIDs)
	templates, err := g.store.GiftTemplatesByIDs(ctx, slices.Compact(templateIDs))
	if err != nil {
		return nil, err
	}
	usages, err := g.store.LastGiftUsages(ctx, ids)
	if err != nil {
		return nil, err
	}
	byTemplate, last := map[int64]*db.GiftTemplatesByIDsRow{}, map[int64]*db.LastGiftUsagesRow{}
	for i := range templates {
		byTemplate[templates[i].GiftCardTemplate.ID] = &templates[i]
	}
	for i := range usages {
		last[usages[i].GiftCardUsage.CodeID] = &usages[i]
	}
	out := make([]GiftCode, len(rows))
	for i, row := range rows {
		template := byTemplate[row.GiftCardCode.TemplateID]
		out[i] = GiftCode{row, template.GiftCardTemplate, last[row.GiftCardCode.ID], template.PlanName}
	}
	return out, nil
}

func (g *GiftCards) Codes(ctx context.Context, f GiftCodeFilter, page httpx.Page) ([]GiftCode, int64, error) {
	p, ok, err := f.params()
	if err != nil || !ok {
		return nil, 0, err
	}
	total, err := g.store.CountGiftCodes(ctx, db.CountGiftCodesParams{
		TemplateID: p.TemplateID, BatchID: p.BatchID, Pattern: p.Pattern, Status: p.Status,
	})
	if err != nil {
		return nil, 0, err
	}
	p.Limit, p.Offset = page.Limit, page.Offset
	rows, err := g.codes(ctx, p)
	return rows, total, err
}

// ExportCodes 检查筛选条件并返回写出 CSV 的函数。
func (g *GiftCards) ExportCodes(ctx context.Context, f GiftCodeFilter) (func(io.Writer, httpx.Translate) error, error) {
	p, ok, err := f.params()
	if err != nil {
		return nil, err
	}
	return func(w io.Writer, translate httpx.Translate) error {
		out, err := newCSV(w)
		if err != nil {
			return err
		}
		if err := out.row(
			translate(httpx.Term("兑换码")), translate(httpx.Term("模板")), translate(httpx.Term("类型")), translate(httpx.Term("奖励")),
			translate(httpx.Term("批次")), translate(httpx.Term("状态")), translate(httpx.Term("已用次数")), translate(httpx.Term("可用次数")),
			translate(httpx.Term("最近使用者")), translate(httpx.Term("最近使用时间")), translate(httpx.Term("到期时间")), translate(httpx.Term("创建时间")),
		); err != nil || !ok {
			return firstError(err, out.finish())
		}
		p.Limit = batchSize
		for {
			rows, err := g.codes(ctx, p)
			if err != nil {
				return err
			}
			for i := range rows {
				c, template := &rows[i].GiftCardCode, &rows[i].Template
				var user, usedAt string
				if last := rows[i].Last; last != nil {
					usedAt = csvTime(&last.GiftCardUsage.CreatedAt, "")
					if user = last.Email.String; !last.Email.Valid {
						user = translate(httpx.Term("已删除的用户"))
					}
				}
				if err := out.row(
					c.Code, template.Name, translate(GiftType(template.Type).label()), rows[i].Content().cell(translate),
					strconv.FormatInt(c.BatchID, 10), translate(GiftCodeStatus(rows[i].Status).label()),
					strconv.Itoa(int(c.UsedCount)), strconv.Itoa(int(c.MaxUses)), user, usedAt,
					csvTime(c.ExpiresAt, translate(httpx.Term("长期有效"))), csvTime(&c.CreatedAt, ""),
				); err != nil {
					return err
				}
				p.BeforeID = &c.ID
			}
			if err := out.finish(); err != nil || len(rows) < batchSize {
				return err
			}
		}
	}, nil
}

type GiftCodeInput struct {
	Enabled   bool       `json:"enabled"`
	MaxUses   int32      `json:"max_uses"`
	ExpiresAt *time.Time `json:"expires_at"`
}

func (g *GiftCards) UpdateCode(ctx context.Context, id int64, in GiftCodeInput) (err error) {
	if err := inRange("可用次数", int64(in.MaxUses), 1, maxGiftCodeUses); err != nil {
		return err
	}
	if in.ExpiresAt, err = normalizeExpiry(in.ExpiresAt); err != nil {
		return err
	}
	return g.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		code, err := q.LockGiftCode(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if in.MaxUses < code.UsedCount {
			return httpx.Conflictf("可用次数不能少于已用的 %d 次", code.UsedCount)
		}
		return affected(q.UpdateGiftCode(ctx, db.UpdateGiftCodeParams{Enabled: in.Enabled, MaxUses: in.MaxUses, ExpiresAt: in.ExpiresAt, ID: id}))
	})
}

func (g *GiftCards) SetCodeEnabled(ctx context.Context, id int64, enabled bool) error {
	return affected(g.store.SetGiftCodeEnabled(ctx, db.SetGiftCodeEnabledParams{Enabled: enabled, ID: id}))
}

func (g *GiftCards) DeleteCode(ctx context.Context, id int64) error {
	err := affected(g.store.DeleteGiftCode(ctx, id))
	if store.IsReferenced(err) {
		return httpx.Conflict("该兑换码已被使用，不能删除，可以停用")
	}
	return err
}

// GiftUsageFilter 的零值表示不限。
type GiftUsageFilter struct {
	// Query 匹配兑换码或用户的邮箱
	Query              string
	TemplateID, UserID *int64
}

func (g *GiftCards) Usages(ctx context.Context, f GiftUsageFilter, page httpx.Page) ([]db.ListGiftUsagesRow, int64, error) {
	pattern := likePattern(f.Query)
	if !isVisibleASCII(pattern) {
		return nil, 0, nil
	}
	total, err := g.store.CountGiftUsages(ctx, db.CountGiftUsagesParams{TemplateID: f.TemplateID, UserID: f.UserID, Pattern: pattern})
	if err != nil {
		return nil, 0, err
	}
	rows, err := g.store.ListGiftUsages(ctx, db.ListGiftUsagesParams{
		TemplateID: f.TemplateID, UserID: f.UserID, Pattern: pattern, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// GiftStats 是礼品卡的总数，以及一段时间内每天的兑换次数。
type GiftStats struct {
	db.GiftCardTotalsRow
	// Today 是服务器时区的日期
	Today time.Time
	Daily []db.DailyGiftUsagesRow
}

// Stats 返回总数与 r 内每天的兑换次数，没有兑换的日期为零，日期按服务器时区划分。
func (g *GiftCards) Stats(ctx context.Context, r DayRange) (out GiftStats, err error) {
	out.Today = dateOf(time.Now())
	if out.GiftCardTotalsRow, err = g.store.GiftCardTotals(ctx); err != nil {
		return out, err
	}
	for day := range r.each() {
		out.Daily = append(out.Daily, db.DailyGiftUsagesRow{Day: day})
	}
	for _, span := range r.spans() {
		rows, err := g.store.DailyGiftUsages(ctx, db.DailyGiftUsagesParams{UtcOffset: span.offset, FromTime: span.from, ToTime: span.to})
		if err != nil {
			return out, err
		}
		// 切换夏令时的当天分在两段中，需要累加
		for _, row := range rows {
			out.Daily[int(row.Day.Sub(r.From)/(24*time.Hour))].Count += row.Count
		}
	}
	return out, nil
}

// History 返回用户自己的兑换记录，新的在前。
func (g *GiftCards) History(ctx context.Context, userID int64, page httpx.Page) ([]db.ListUserGiftUsagesRow, int64, error) {
	total, err := g.store.CountUserGiftUsages(ctx, &userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := g.store.ListUserGiftUsages(ctx, db.ListUserGiftUsagesParams{UserID: &userID, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// errInvalidGiftCode 不区分不存在、已停用、已过期和已用完，避免透露某个兑换码是否存在。
var errInvalidGiftCode = httpx.Invalid("兑换码不正确，或已失效")

var errGiftUsed = httpx.Conflict("你已经兑换过这张礼品卡")

// giftRedemption 是一次兑换中已锁定的数据。
type giftRedemption struct {
	user LockedUser
	// inviter 在不需要奖励邀请人时为 nil
	inviter  *db.User
	template db.GiftCardTemplate
	code     db.GiftCardCode
	now      time.Time
}

// GiftOffer 是一张可以兑换的礼品卡，奖励已按节日倍数计算。
type GiftOffer struct {
	Template db.GiftCardTemplate
	// Plan 是赠送的套餐，没有时为 nil
	Plan   *db.Plan
	Reward billing.GiftReward
	// Pool 是可能抽中的奖励，不含权重
	Pool         []billing.GiftReward
	BonusPercent int32
}

// Check 返回用户能够兑换的礼品卡，不能兑换时返回原因。随机奖励在兑换时才抽取。
func (g *GiftCards) Check(ctx context.Context, userID int64, ip, code string) (offer *GiftOffer, err error) {
	err = g.open(ctx, userID, ip, code, func(q *db.Queries, r *giftRedemption) error {
		bonus := r.template.Rules.BonusAt(r.now)
		offer = &GiftOffer{Template: r.template, Reward: r.template.Reward.Scale(bonus), BonusPercent: bonus}
		for _, item := range r.template.Pool {
			offer.Pool = append(offer.Pool, item.Scale(bonus))
		}
		if r.template.PlanID != nil {
			offer.Plan = r.user.Plans[*r.template.PlanID]
		}
		return nil
	})
	return offer, err
}

// GiftResult 是兑换实际得到的奖励。
type GiftResult struct {
	Template db.GiftCardTemplate
	Reward   billing.GiftReward
	PlanName string
	PlanDays *int32
}

// Redeem 兑换礼品卡，重新检查全部条件并在同一事务内发放奖励。用户兑换过时返回当时的结果，因此响应丢失后可以重复提交。
func (g *GiftCards) Redeem(ctx context.Context, userID int64, ip, code string) (result *GiftResult, err error) {
	err = g.open(ctx, userID, ip, code, func(q *db.Queries, r *giftRedemption) error {
		result, err = g.grant(ctx, q, r)
		return err
	})
	if errors.Is(err, errGiftUsed) {
		u, err := g.store.GiftUsageOfCode(ctx, db.GiftUsageOfCodeParams{Code: normalizeCode(code), UserID: &userID})
		return &GiftResult{Template: u.GiftCardTemplate, Reward: u.Reward, PlanName: u.PlanName, PlanDays: u.PlanDays}, err
	}
	return result, err
}

// open 依次锁定套餐、用户、模板、兑换码并检查能否兑换，再执行 fn。
func (g *GiftCards) open(ctx context.Context, userID int64, ip, code string, fn func(*db.Queries, *giftRedemption) error) error {
	code = normalizeCode(code)
	return g.guard.try(userID, ip, errInvalidGiftCode, func() error {
		if !giftCodePattern.MatchString(code) {
			return errInvalidGiftCode
		}
		return g.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
			r, err := lockGift(ctx, q, userID, code)
			if err != nil {
				return err
			}
			if err := r.check(ctx, q); err != nil {
				return err
			}
			return fn(q, r)
		})
	})
}

func lockGift(ctx context.Context, q *db.Queries, userID int64, code string) (*giftRedemption, error) {
	found, err := q.GiftCodeByCode(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvalidGiftCode
	}
	if err != nil {
		return nil, err
	}
	template, err := q.GiftTemplateByID(ctx, found.TemplateID)
	if err != nil {
		return nil, err
	}
	user, err := q.UserByID(ctx, userID)
	if err != nil {
		return nil, notFound(err)
	}
	ids, planIDs := []int64{userID}, []int64{}
	if template.Rules.InviterPercent > 0 && user.InviterID != nil {
		ids = append(ids, *user.InviterID)
	}
	if template.PlanID != nil {
		planIDs = append(planIDs, *template.PlanID)
	}
	users, plans, err := lockUsersWithPlans(ctx, q, ids, planIDs...)
	if err != nil {
		return nil, err
	}
	r := &giftRedemption{now: time.Now()}
	for i := range users {
		if users[i].ID == userID {
			r.user = LockedUser{User: users[i], Plans: plans}
		} else {
			r.inviter = &users[i]
		}
	}
	if r.user.ID == 0 {
		return nil, httpx.ErrNotFound
	}
	if r.template, err = q.ShareGiftTemplate(ctx, template.ID); err != nil {
		return nil, err
	}
	// 等待加锁期间改变时重新开始，否则没有锁定需要的套餐和邀请人
	if !equalPtr(r.template.PlanID, template.PlanID) || !equalPtr(r.user.InviterID, user.InviterID) ||
		(r.template.Rules.InviterPercent > 0) != (template.Rules.InviterPercent > 0) {
		return nil, store.ErrRetry
	}
	// 模板保存后，赠送的套餐可能改为不限设备数
	if r.template.PlanID != nil && plans[*r.template.PlanID].DeviceLimit == nil {
		r.template.Reward.Devices = 0
	}
	r.code, err = q.LockGiftCode(ctx, found.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvalidGiftCode
	}
	return r, err
}

func equalPtr[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }

// activePlan 表示用户的套餐尚未到期。
func (r *giftRedemption) activePlan() bool {
	return r.user.PlanID != nil && (r.user.ExpiredAt == nil || r.user.ExpiredAt.After(r.now))
}

// check 检查用户能否兑换。兑换码本身有效之后，才说明用户不满足哪项条件。
func (r *giftRedemption) check(ctx context.Context, q *db.Queries) error {
	used, err := q.UsedGiftCode(ctx, db.UsedGiftCodeParams{CodeID: r.code.ID, UserID: &r.user.ID})
	if err != nil {
		return err
	}
	if used {
		return errGiftUsed
	}
	if !r.template.Enabled || !r.code.Enabled || r.code.UsedCount >= r.code.MaxUses ||
		r.code.ExpiresAt != nil && !r.code.ExpiresAt.After(r.now) {
		return errInvalidGiftCode
	}
	if err := r.checkReward(ctx, q); err != nil {
		return err
	}
	return r.checkRules(ctx, q)
}

// checkReward 检查奖励对用户当前的套餐都有作用，随机奖励要求每一项都有作用，避免抽中后得不到。
func (r *giftRedemption) checkReward(ctx context.Context, q *db.Queries) error {
	if r.template.PlanID != nil {
		if r.activePlan() {
			return httpx.Conflict("当前套餐到期后才能兑换这张礼品卡")
		}
		// 待支付的订单开通后会替换赠送的套餐
		return requireNoUnfinished(ctx, q, r.user.ID)
	}
	all := r.template.Reward
	for _, item := range r.template.Pool {
		all = all.Plus(item.GiftReward)
	}
	switch {
	case (all.Traffic > 0 || all.Days > 0 || all.Devices > 0 || all.ResetTraffic) && !r.activePlan():
		return httpx.Conflict("需要有使用中的套餐才能兑换这张礼品卡")
	case all.Days > 0 && r.user.ExpiredAt == nil:
		return httpx.Conflict("这张礼品卡会延长有效期，你的套餐长期有效，不需要兑换")
	case all.Devices > 0 && r.user.DeviceLimit == nil:
		return httpx.Conflict("这张礼品卡会增加设备数，你的套餐不限设备数，不需要兑换")
	case r.trafficUseless():
		return httpx.Conflict("你的已用流量超出额度较多，兑换后仍然不能使用，请在流量重置后再兑换")
	}
	return nil
}

// trafficUseless 表示可能得到的流量抵不上已超出额度的用量，得到后仍不能使用。
func (r *giftRedemption) trafficUseless() bool {
	if resetDue(r.now, r.user.NextResetAt, r.user.ExpiredAt) {
		return false
	}
	pool := r.template.Pool
	if len(pool) == 0 {
		pool = billing.GiftPool{{}}
	}
	return slices.ContainsFunc(pool, func(item billing.GiftPoolItem) bool {
		reward := r.template.Reward.Plus(item.GiftReward).Scale(r.template.Rules.BonusAt(r.now))
		return reward.Traffic > 0 && !reward.ResetTraffic && r.user.Upload+r.user.Download >= r.user.TrafficLimit+reward.Traffic
	})
}

func (r *giftRedemption) checkRules(ctx context.Context, q *db.Queries) error {
	rules := &r.template.Rules
	if rules.NewUserDays != nil && r.now.After(r.user.CreatedAt.AddDate(0, 0, int(*rules.NewUserDays))) {
		return httpx.Conflictf("这张礼品卡仅限注册不超过 %d 天的用户兑换", *rules.NewUserDays)
	}
	if rules.InvitedOnly && r.user.InviterID == nil {
		return httpx.Conflict("这张礼品卡仅限受邀注册的用户兑换")
	}
	if !r.activePlan() && len(rules.PlanIDs) > 0 ||
		r.activePlan() && (!rules.PlanIDs.Allows(*r.user.PlanID) || slices.Contains(rules.ExcludedPlanIDs, *r.user.PlanID)) {
		return httpx.Conflict("这张礼品卡不适用于你当前的套餐")
	}
	if rules.PaidUsersOnly {
		paid, err := q.HasPurchase(ctx, &r.user.ID)
		if err != nil {
			return err
		}
		if !paid {
			return httpx.Conflict("这张礼品卡仅限购买过套餐的用户兑换")
		}
	}
	if rules.MaxPerUser == nil && rules.CooldownHours == nil {
		return nil
	}
	past, err := q.GiftUsesOfUser(ctx, db.GiftUsesOfUserParams{UserID: &r.user.ID, TemplateID: r.template.ID})
	if err != nil {
		return err
	}
	if rules.MaxPerUser != nil && past.Uses >= int64(*rules.MaxPerUser) {
		return httpx.Conflict("你兑换这类礼品卡的次数已达上限")
	}
	if rules.CooldownHours != nil && past.Uses > 0 {
		if left := int64(*rules.CooldownHours)*3600 - past.SecondsSince; left > 0 {
			return httpx.Conflictf("还需等待 %d 小时才能再次兑换这类礼品卡", (left+3599)/3600)
		}
	}
	return nil
}

// draw 抽取随机奖励，与固定奖励合并后乘以节日倍数。
func (r *giftRedemption) draw() (reward billing.GiftReward, bonus int32, err error) {
	reward, bonus = r.template.Reward, r.template.Rules.BonusAt(r.now)
	if len(r.template.Pool) > 0 {
		n, err := rand.Int(rand.Reader, big.NewInt(r.template.Pool.TotalWeight()))
		if err != nil {
			return reward, bonus, err
		}
		reward = reward.Plus(r.template.Pool.Pick(n.Int64()))
	}
	return reward.Scale(bonus), bonus, nil
}

// grant 发放奖励并记录兑换。
func (g *GiftCards) grant(ctx context.Context, q *db.Queries, r *giftRedemption) (*GiftResult, error) {
	reward, bonus, err := r.draw()
	if err != nil {
		return nil, err
	}
	usage := db.CreateGiftUsageParams{
		CodeID: r.code.ID, TemplateID: r.template.ID, UserID: &r.user.ID, Reward: reward, PlanDays: r.template.PlanDays, BonusPercent: bonus,
	}
	if err := g.changeUser(ctx, q, r, reward); err != nil {
		return nil, err
	}
	if r.template.PlanID != nil {
		usage.PlanName = r.user.Plan().Name
		if usage.ResetLogID, err = q.LastResetLog(ctx, r.user.ID); err != nil {
			return nil, err
		}
	}
	err = BalanceChange{UserID: r.user.ID, Account: AccountBalance, Kind: BalanceGiftCard, Amount: reward.Balance, Ref: r.code.Code}.Apply(ctx, q)
	if err != nil {
		return nil, err
	}
	if usage.InviterReward, err = r.rewardInviter(ctx, q, reward); err != nil {
		return nil, err
	}
	if usage.InviterReward != (billing.GiftReward{}) {
		usage.InviterID = &r.inviter.ID
	}
	if err := q.UseGiftCode(ctx, r.code.ID); err != nil {
		return nil, err
	}
	if _, err := q.CreateGiftUsage(ctx, usage); err != nil {
		return nil, err
	}
	return &GiftResult{Template: r.template, Reward: reward, PlanName: usage.PlanName, PlanDays: usage.PlanDays}, nil
}

// changeUser 按奖励修改用户的套餐、流量、有效期与设备数。
func (g *GiftCards) changeUser(ctx context.Context, q *db.Queries, r *giftRedemption, reward billing.GiftReward) error {
	user, settings := &r.user, g.settings.Get()
	reason := ResetReason{Source: ResetByGift, Note: r.code.Code}
	switch {
	case r.template.PlanID != nil:
		// 与新购套餐相同：清零用量，从现在起算，之前礼品卡增加的流量和设备数失效
		if err := g.resets.Reset(ctx, q, &user.User, user.Plan(), reason); err != nil {
			return err
		}
		user.GiftTraffic, user.GiftDevices, user.PaidUntil = 0, 0, nil
		var expiredAt *time.Time
		if r.template.PlanDays != nil {
			at := r.now.AddDate(0, 0, int(*r.template.PlanDays)).UTC().Truncate(time.Second)
			expiredAt = &at
		}
		if err := user.setPlan(ctx, q, settings, user.Plans[*r.template.PlanID], expiredAt, r.now); err != nil {
			return err
		}
	case reward.ResetTraffic:
		if err := g.resets.Reset(ctx, q, &user.User, user.Plan(), reason); err != nil {
			return err
		}
	case resetDue(r.now, user.NextResetAt, user.ExpiredAt):
		// 补上已到时间但定时任务尚未执行的重置，之后才能改写下次时间
		if err := g.resets.Reset(ctx, q, &user.User, user.Plan(), ResetReason{Source: ResetScheduled}); err != nil {
			return err
		}
	}
	if reward.Traffic == 0 && reward.Days == 0 && reward.Devices == 0 {
		return nil
	}
	user.TrafficLimit += reward.Traffic
	user.GiftTraffic += reward.Traffic
	if user.DeviceLimit != nil {
		devices := *user.DeviceLimit + reward.Devices
		user.DeviceLimit = &devices
		user.GiftDevices += reward.Devices
	}
	if reward.Days > 0 {
		at := user.ExpiredAt.AddDate(0, 0, int(reward.Days))
		if at.Year() > maxExpiryYear {
			return errExpiryLimit
		}
		user.extendGift(&at)
		if err := moveOrders(ctx, q, user.User); err != nil {
			return err
		}
	}
	if err := validateLimits(user.TrafficLimit, nil, user.DeviceLimit); err != nil {
		return httpx.Conflict("流量或设备数已达上限，不能继续增加")
	}
	return user.savePlan(ctx, q, settings, r.now)
}

// extendGift 把到期时间改为更晚的 at，增加的时间不算作付费的时间。
func (u *LockedUser) extendGift(at *time.Time) {
	if u.PaidUntil == nil || u.PaidUntil.After(*u.ExpiredAt) {
		u.PaidUntil = u.ExpiredAt
	}
	u.ExpiredAt = at
}

// rewardInviter 按比例给邀请人发放余额与流量，返回实际发放的奖励。流量只发给套餐有效的邀请人。
func (r *giftRedemption) rewardInviter(ctx context.Context, q *db.Queries, reward billing.GiftReward) (billing.GiftReward, error) {
	inviter := r.inviter
	if inviter == nil || inviter.Banned {
		return billing.GiftReward{}, nil
	}
	share := billing.GiftReward{Balance: reward.Balance, Traffic: reward.Traffic}.Scale(r.template.Rules.InviterPercent)
	active := inviter.PlanID != nil && (inviter.ExpiredAt == nil || inviter.ExpiredAt.After(r.now))
	if !active || inviter.TrafficLimit+share.Traffic > maxTraffic {
		share.Traffic = 0
	}
	if share.Traffic > 0 {
		inviter.TrafficLimit += share.Traffic
		inviter.GiftTraffic += share.Traffic
		err := q.SaveGiftTraffic(ctx, db.SaveGiftTrafficParams{
			Upload: inviter.Upload, Download: inviter.Download, TrafficLimit: inviter.TrafficLimit, GiftTraffic: inviter.GiftTraffic, ID: inviter.ID,
		})
		if err != nil {
			return share, err
		}
	}
	return share, BalanceChange{
		UserID: inviter.ID, Account: AccountBalance, Kind: BalanceGiftCard, Amount: share.Balance, Ref: r.code.Code,
	}.Apply(ctx, q)
}
