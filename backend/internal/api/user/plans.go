package user

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type plan struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	TrafficLimit int64  `json:"traffic_limit"`
	SpeedLimit   *int32 `json:"speed_limit"`
	DeviceLimit  *int32 `json:"device_limit"`
	// ResetMethod 是实际生效的方式，不会是 system
	ResetMethod  service.ResetMethod  `json:"reset_method"`
	Prices       billing.Prices       `json:"prices"`
	Tags         billing.Tags         `json:"tags"`
	Description  string               `json:"description"`
	Remaining    *int64               `json:"remaining"`
	Availability service.Availability `json:"availability"`
	Current      bool                 `json:"current"`
	Resettable   bool                 `json:"resettable"`
	// OrderTypes 是购买各周期时的订单类型
	OrderTypes map[billing.Period]billing.OrderType `json:"order_types"`
}

func (h *Handler) newPlan(p *service.PlanOffer) plan {
	types := make(map[billing.Period]billing.OrderType, len(p.Prices))
	for period := range p.Prices {
		types[period] = p.OrderType(period)
	}
	return plan{
		ID: p.ID, Name: p.Name, TrafficLimit: p.TrafficLimit, SpeedLimit: p.SpeedLimit, DeviceLimit: p.DeviceLimit,
		ResetMethod: h.Settings.Get().ResolveReset(service.ResetMethod(p.ResetMethod)), Prices: p.Prices, Tags: p.Tags,
		Description: p.Description, Remaining: p.Remaining, Availability: p.Availability, Current: p.Current,
		Resettable: p.Resettable, OrderTypes: types,
	}
}

func (h *Handler) newPlans(offers []service.PlanOffer, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	out := make([]plan, len(offers))
	for i := range offers {
		out[i] = h.newPlan(&offers[i])
	}
	return out, nil
}

func (h *Handler) listPublicPlans(c *gin.Context) (any, error) {
	return h.newPlans(h.Orders.PublicOffers(c.Request.Context()))
}

func (h *Handler) listPlans(c *gin.Context) (any, error) {
	return h.newPlans(h.Orders.Offers(c.Request.Context(), session.Current(c)))
}

func (h *Handler) getPlan(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	offer, err := h.Orders.Offer(c.Request.Context(), session.Current(c), id)
	if err != nil {
		return nil, err
	}
	return h.newPlan(offer), nil
}
