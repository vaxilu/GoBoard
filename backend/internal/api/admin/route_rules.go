package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) listRouteRules(c *gin.Context) (any, error) {
	return h.Routes.Rules(c.Request.Context())
}

func (h *Handler) createRouteRule(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.RouteRuleInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Routes.CreateRule(c.Request.Context(), in))
}

func (h *Handler) updateRouteRule(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.RouteRuleInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.UpdateRule(c.Request.Context(), id, in)
}

func (h *Handler) sortRouteRules(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.SortRules(c.Request.Context(), in.IDs)
}

func (h *Handler) deleteRouteRule(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.DeleteRule(c.Request.Context(), id)
}

func (h *Handler) listOutbounds(c *gin.Context) (any, error) {
	return h.Routes.Outbounds(c.Request.Context())
}

func (h *Handler) createOutbound(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.OutboundInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Routes.CreateOutbound(c.Request.Context(), in))
}

func (h *Handler) updateOutbound(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.OutboundInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.UpdateOutbound(c.Request.Context(), id, in)
}

func (h *Handler) deleteOutbound(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Routes.DeleteOutbound(c.Request.Context(), id)
}
