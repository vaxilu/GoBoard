package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

type giftCodeInput struct {
	Code string `json:"code"`
}

type giftPlan struct {
	Name         string `json:"name"`
	TrafficLimit int64  `json:"traffic_limit"`
	SpeedLimit   *int32 `json:"speed_limit"`
	DeviceLimit  *int32 `json:"device_limit"`
	// Days 为 null 表示长期有效
	Days *int32 `json:"days"`
}

// giftLook 是模板的外观，为空表示没有。
type giftLook struct {
	IconURL       string `json:"icon_url"`
	BackgroundURL string `json:"background_url"`
	ThemeColor    string `json:"theme_color"`
}

func newGiftLook(t *db.GiftCardTemplate) giftLook {
	return giftLook{t.IconUrl, t.BackgroundUrl, t.ThemeColor}
}

type giftOffer struct {
	giftLook
	Name        string             `json:"name"`
	Description string             `json:"description"`
	Reward      billing.GiftReward `json:"reward"`
	// Pool 是可能抽中的奖励，兑换时随机得到其中一项
	Pool []billing.GiftReward `json:"pool"`
	Plan *giftPlan            `json:"plan"`
	// BonusPercent 是已经计入各项奖励的节日比例，100 表示没有
	BonusPercent int32 `json:"bonus_percent"`
}

func (h *Handler) checkGiftCard(c *gin.Context) (any, error) {
	in, err := httpx.Bind[giftCodeInput](c)
	if err != nil {
		return nil, err
	}
	o, err := h.GiftCards.Check(c.Request.Context(), session.Current(c).ID, c.ClientIP(), in.Code)
	if err != nil {
		return nil, err
	}
	out := giftOffer{
		giftLook: newGiftLook(&o.Template), Name: o.Template.Name, Description: o.Template.Description, Reward: o.Reward, Pool: append([]billing.GiftReward{}, o.Pool...),
		BonusPercent: o.BonusPercent,
	}
	if p := o.Plan; p != nil {
		out.Plan = &giftPlan{p.Name, p.TrafficLimit, p.SpeedLimit, p.DeviceLimit, o.Template.PlanDays}
	}
	return out, nil
}

// giftResult 是实际得到的奖励，PlanName 为空表示没有赠送套餐。
type giftResult struct {
	Name     string             `json:"name"`
	Reward   billing.GiftReward `json:"reward"`
	PlanName string             `json:"plan_name"`
	PlanDays *int32             `json:"plan_days"`
}

func (h *Handler) redeemGiftCard(c *gin.Context) (any, error) {
	in, err := httpx.Bind[giftCodeInput](c)
	if err != nil {
		return nil, err
	}
	r, err := h.GiftCards.Redeem(c.Request.Context(), session.Current(c).ID, c.ClientIP(), in.Code)
	if err != nil {
		return nil, err
	}
	return struct {
		giftLook
		giftResult
	}{newGiftLook(&r.Template), giftResult{r.Template.Name, r.Reward, r.PlanName, r.PlanDays}}, nil
}

type giftHistoryItem struct {
	ID int64 `json:"id"`
	// CodeSuffix 是兑换码的最后 4 位
	CodeSuffix string `json:"code_suffix"`
	giftResult
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) listGiftHistory(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.GiftCards.History(c.Request.Context(), session.Current(c).ID, page)
	if err != nil {
		return nil, err
	}
	items := make([]giftHistoryItem, len(rows))
	for i, r := range rows {
		u := &r.GiftCardUsage
		items[i] = giftHistoryItem{u.ID, r.Code[len(r.Code)-4:], giftResult{r.TemplateName, u.Reward, u.PlanName, u.PlanDays}, u.CreatedAt}
	}
	return httpx.List[giftHistoryItem]{Items: items, Total: total}, nil
}
