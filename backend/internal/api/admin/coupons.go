package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type coupon struct {
	ID         int64           `json:"id"`
	Code       string          `json:"code"`
	Name       string          `json:"name"`
	Type       string          `json:"type"`
	Value      int64           `json:"value"`
	Enabled    bool            `json:"enabled"`
	MaxUses    *int32          `json:"max_uses"`
	MaxPerUser *int32          `json:"max_per_user"`
	UsedCount  int32           `json:"used_count"`
	PlanIDs    billing.PlanIDs `json:"plan_ids"`
	Periods    billing.Periods `json:"periods"`
	StartsAt   *time.Time      `json:"starts_at"`
	EndsAt     *time.Time      `json:"ends_at"`
	CreatedAt  time.Time       `json:"created_at"`
	Status     string          `json:"status"`
}

func (h *Handler) listCoupons(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.CouponFilter{
		Query: c.Query("q"), Type: service.CouponType(c.Query("type")), Status: service.CouponStatus(c.Query("status")), Sort: c.Query("sort"),
	}
	rows, total, err := h.Coupons.List(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]coupon, len(rows))
	for i := range rows {
		r := &rows[i].Coupon
		items[i] = coupon{
			r.ID, r.Code, r.Name, r.Type, r.Value, r.Enabled, r.MaxUses, r.MaxPerUser, r.UsedCount, r.PlanIds, r.Periods,
			r.StartsAt, r.EndsAt, r.CreatedAt, rows[i].Status,
		}
	}
	return httpx.List[coupon]{Items: items, Total: total}, nil
}

func (h *Handler) createCoupon(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.CouponInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Coupons.Create(c.Request.Context(), in))
}

func (h *Handler) generateCoupons(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.GenerateCouponsInput](c)
	if err != nil {
		return nil, err
	}
	write, err := h.Coupons.Generate(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return httpx.File{Name: "coupons.csv", Write: write}, nil
}

func (h *Handler) updateCoupon(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.CouponInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Coupons.Update(c.Request.Context(), id, in)
}

type enabledInput struct {
	Enabled bool `json:"enabled"`
}

func (h *Handler) setCouponEnabled(c *gin.Context) (any, error) {
	id, in, err := bindWithID[enabledInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Coupons.SetEnabled(c.Request.Context(), id, in.Enabled)
}

func (h *Handler) deleteCoupon(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Coupons.Delete(c.Request.Context(), id)
}
