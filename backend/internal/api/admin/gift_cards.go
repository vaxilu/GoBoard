package admin

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type giftTemplate struct {
	ID          int64              `json:"id"`
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Type        string             `json:"type"`
	Enabled     bool               `json:"enabled"`
	PlanID      *int64             `json:"plan_id"`
	PlanName    string             `json:"plan_name"`
	PlanDays    *int32             `json:"plan_days"`
	Reward      billing.GiftReward `json:"reward"`
	Pool        billing.GiftPool   `json:"pool"`
	Rules       billing.GiftRules  `json:"rules"`
	// Codes、Usages 是已生成的兑换码数与兑换次数
	Codes     int64     `json:"codes"`
	Usages    int64     `json:"usages"`
	CreatedAt time.Time `json:"created_at"`
	Sort      int32     `json:"sort"`
	// 以下在用户兑换时显示，为空表示没有
	IconURL       string `json:"icon_url"`
	BackgroundURL string `json:"background_url"`
	ThemeColor    string `json:"theme_color"`
}

func (h *Handler) listGiftTemplates(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.GiftTemplateFilter{Query: c.Query("q"), Type: service.GiftType(c.Query("type"))}
	if s := c.Query("enabled"); s != "" {
		enabled, err := strconv.ParseBool(s)
		if err != nil {
			return nil, httpx.ErrBadRequest
		}
		filter.Enabled = &enabled
	}
	rows, total, err := h.GiftCards.Templates(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	out := make([]giftTemplate, len(rows))
	for i, r := range rows {
		t := &r.GiftCardTemplate
		out[i] = giftTemplate{
			t.ID, t.Name, t.Description, t.Type, t.Enabled, t.PlanID, r.PlanName, t.PlanDays, t.Reward, t.Pool, t.Rules,
			r.Codes, r.Usages, t.CreatedAt, t.Sort, t.IconUrl, t.BackgroundUrl, t.ThemeColor,
		}
	}
	return httpx.List[giftTemplate]{Items: out, Total: total}, nil
}

type giftTemplateOption struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

func (h *Handler) listGiftTemplateOptions(c *gin.Context) (any, error) {
	rows, err := h.GiftCards.TemplateOptions(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]giftTemplateOption, len(rows))
	for i, r := range rows {
		out[i] = giftTemplateOption(r)
	}
	return out, nil
}

func (h *Handler) createGiftTemplate(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.GiftTemplateInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.GiftCards.CreateTemplate(c.Request.Context(), in))
}

func (h *Handler) updateGiftTemplate(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.GiftTemplateInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.UpdateTemplate(c.Request.Context(), id, in)
}

func (h *Handler) setGiftTemplateEnabled(c *gin.Context) (any, error) {
	id, in, err := bindWithID[enabledInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.SetTemplateEnabled(c.Request.Context(), id, in.Enabled)
}

func (h *Handler) deleteGiftTemplate(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.DeleteTemplate(c.Request.Context(), id)
}

type giftCode struct {
	ID           int64      `json:"id"`
	Code         string     `json:"code"`
	TemplateID   int64      `json:"template_id"`
	TemplateName string     `json:"template_name"`
	BatchID      int64      `json:"batch_id"`
	Status       string     `json:"status"`
	Enabled      bool       `json:"enabled"`
	MaxUses      int32      `json:"max_uses"`
	UsedCount    int32      `json:"used_count"`
	ExpiresAt    *time.Time `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	Type         string     `json:"type"`
	// Reward 等是兑换可以得到的奖励，仅供一人使用的兑换码使用后为实际得到的奖励。PlanName 为空表示没有赠送套餐
	Reward   billing.GiftReward `json:"reward"`
	PlanName string             `json:"plan_name"`
	PlanDays *int32             `json:"plan_days"`
	// Random 是随机奖励的项数
	Random int `json:"random"`
	// LastUsedAt 为 null 表示没有使用过，其余两项是最近的使用者，用户删除后为 null
	LastUsedAt    *time.Time `json:"last_used_at"`
	LastUserID    *int64     `json:"last_user_id"`
	LastUserEmail *string    `json:"last_user_email"`
}

// queryID 读取可选的 ID 参数。
func queryID(c *gin.Context, name string) (*int64, error) {
	s := c.Query(name)
	if s == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, httpx.ErrBadRequest
	}
	return &id, nil
}

func newGiftCodeFilter(c *gin.Context) (f service.GiftCodeFilter, err error) {
	f = service.GiftCodeFilter{Query: c.Query("q"), Status: service.GiftCodeStatus(c.Query("status"))}
	if f.TemplateID, err = queryID(c, "template_id"); err != nil {
		return f, err
	}
	f.BatchID, err = queryID(c, "batch_id")
	return f, err
}

func (h *Handler) listGiftCodes(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter, err := newGiftCodeFilter(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.GiftCards.Codes(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]giftCode, len(rows))
	for i := range rows {
		r, g := &rows[i], &rows[i].GiftCardCode
		content := r.Content()
		items[i] = giftCode{
			ID: g.ID, Code: g.Code, TemplateID: g.TemplateID, TemplateName: r.Template.Name, BatchID: g.BatchID, Status: r.Status,
			Enabled: g.Enabled, MaxUses: g.MaxUses, UsedCount: g.UsedCount, ExpiresAt: g.ExpiresAt, CreatedAt: g.CreatedAt, Type: r.Template.Type,
			Reward: content.Reward, PlanName: content.PlanName, PlanDays: content.PlanDays, Random: content.Random,
		}
		if last := r.Last; last != nil {
			items[i].LastUsedAt, items[i].LastUserID = &last.GiftCardUsage.CreatedAt, last.GiftCardUsage.UserID
			if last.Email.Valid {
				items[i].LastUserEmail = &last.Email.String
			}
		}
	}
	return httpx.List[giftCode]{Items: items, Total: total}, nil
}

func (h *Handler) generateGiftCodes(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.GenerateGiftCodesInput](c)
	if err != nil {
		return nil, err
	}
	id, err := h.GiftCards.Generate(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"batch_id": id}, nil
}

func (h *Handler) exportGiftCodes(c *gin.Context) (any, error) {
	filter, err := newGiftCodeFilter(c)
	if err != nil {
		return nil, err
	}
	write, err := h.GiftCards.ExportCodes(c.Request.Context(), filter)
	if err != nil {
		return nil, err
	}
	httpx.AllowSlow(c, exportTimeout)
	return httpx.File{Name: "gift-cards.csv", Write: write}, nil
}

func (h *Handler) updateGiftCode(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.GiftCodeInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.UpdateCode(c.Request.Context(), id, in)
}

func (h *Handler) setGiftCodeEnabled(c *gin.Context) (any, error) {
	id, in, err := bindWithID[enabledInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.SetCodeEnabled(c.Request.Context(), id, in.Enabled)
}

func (h *Handler) deleteGiftCode(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.GiftCards.DeleteCode(c.Request.Context(), id)
}

type giftUsage struct {
	ID           int64  `json:"id"`
	Code         string `json:"code"`
	TemplateName string `json:"template_name"`
	// UserID、Email 在用户删除后为 null
	UserID       *int64             `json:"user_id"`
	Email        *string            `json:"email"`
	Reward       billing.GiftReward `json:"reward"`
	PlanName     string             `json:"plan_name"`
	PlanDays     *int32             `json:"plan_days"`
	BonusPercent int32              `json:"bonus_percent"`
	// InviterID 为 null 表示没有奖励邀请人，或邀请人已删除
	InviterID     *int64             `json:"inviter_id"`
	InviterEmail  *string            `json:"inviter_email"`
	InviterReward billing.GiftReward `json:"inviter_reward"`
	CreatedAt     time.Time          `json:"created_at"`
}

func (h *Handler) listGiftUsages(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.GiftUsageFilter{Query: c.Query("q")}
	if filter.TemplateID, err = queryID(c, "template_id"); err != nil {
		return nil, err
	}
	if filter.UserID, err = queryID(c, "user_id"); err != nil {
		return nil, err
	}
	rows, total, err := h.GiftCards.Usages(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]giftUsage, len(rows))
	for i, r := range rows {
		u := &r.GiftCardUsage
		items[i] = giftUsage{
			ID: u.ID, Code: r.Code, TemplateName: r.TemplateName, UserID: u.UserID, Reward: u.Reward, PlanName: u.PlanName,
			PlanDays: u.PlanDays, BonusPercent: u.BonusPercent, InviterID: u.InviterID, InviterReward: u.InviterReward, CreatedAt: u.CreatedAt,
		}
		if r.Email.Valid {
			items[i].Email = &r.Email.String
		}
		if r.InviterEmail.Valid {
			items[i].InviterEmail = &r.InviterEmail.String
		}
	}
	return httpx.List[giftUsage]{Items: items, Total: total}, nil
}

type giftStats struct {
	Templates        int64      `json:"templates"`
	EnabledTemplates int64      `json:"enabled_templates"`
	Codes            int64      `json:"codes"`
	UsedCodes        int64      `json:"used_codes"`
	Usages           int64      `json:"usages"`
	Today            string     `json:"today"`
	Daily            []dayCount `json:"daily"`
}

type dayCount struct {
	Date  string `json:"date"`
	Count int64  `json:"count"`
}

func (h *Handler) giftStats(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	s, err := h.GiftCards.Stats(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	out := giftStats{s.Templates, s.EnabledTemplates, s.Codes, s.UsedCodes, s.Usages, s.Today.Format(time.DateOnly), make([]dayCount, len(s.Daily))}
	for i, d := range s.Daily {
		out.Daily[i] = dayCount{d.Day.Format(time.DateOnly), d.Count}
	}
	return out, nil
}
