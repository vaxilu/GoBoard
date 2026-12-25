package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type traffic struct {
	Date     string `json:"date"`
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
}

type plan struct {
	ID        int64  `json:"id"`
	GroupName string `json:"group_name"`
	UserCount int64  `json:"user_count"`
	// ActiveUserCount 是其中未过期的用户数
	ActiveUserCount int64 `json:"active_user_count"`
	service.PlanInput
}

func (h *Handler) listPlans(c *gin.Context) (any, error) {
	rows, err := h.Store.ListPlans(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]plan, len(rows))
	for i, r := range rows {
		p := r.Plan
		out[i] = plan{ID: p.ID, GroupName: r.GroupName, UserCount: r.UserCount, ActiveUserCount: r.ActiveUserCount, PlanInput: service.PlanInput{
			Name: p.Name, GroupID: p.GroupID, TrafficLimit: p.TrafficLimit, SpeedLimit: p.SpeedLimit,
			DeviceLimit: p.DeviceLimit, ResetMethod: service.ResetMethod(p.ResetMethod), Prices: p.Prices,
			Visible: p.Visible, Sellable: p.Sellable, Renewable: p.Renewable, Capacity: p.Capacity, Tags: p.Tags,
			Description: p.Description, Sort: p.Sort,
		}}
	}
	return out, nil
}

func (h *Handler) createPlan(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.PlanInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Catalog.CreatePlan(c.Request.Context(), in))
}

func (h *Handler) updatePlan(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		service.PlanInput
		// ForceUpdate 把额度、限速和设备数同步给该套餐现有的用户
		ForceUpdate bool `json:"force_update"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.UpdatePlan(c.Request.Context(), id, in.PlanInput, in.ForceUpdate)
}

func (h *Handler) setPlanSwitches(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.PlanSwitches](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.SetPlanSwitches(c.Request.Context(), id, in)
}

func (h *Handler) sortPlans(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		IDs []int64 `json:"ids"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.SortPlans(c.Request.Context(), in.IDs)
}

func (h *Handler) deletePlan(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.DeletePlan(c.Request.Context(), id)
}

type group struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	ServerCount int64  `json:"server_count"`
	PlanCount   int64  `json:"plan_count"`
	UserCount   int64  `json:"user_count"`
}

type groupInput struct {
	Name string `json:"name"`
}

func (h *Handler) listGroups(c *gin.Context) (any, error) {
	rows, err := h.Store.ListGroups(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]group, len(rows))
	for i, r := range rows {
		out[i] = group(r)
	}
	return out, nil
}

func (h *Handler) createGroup(c *gin.Context) (any, error) {
	in, err := httpx.Bind[groupInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Catalog.CreateGroup(c.Request.Context(), in.Name))
}

func (h *Handler) updateGroup(c *gin.Context) (any, error) {
	id, in, err := bindWithID[groupInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.UpdateGroup(c.Request.Context(), id, in.Name)
}

func (h *Handler) deleteGroup(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.DeleteGroup(c.Request.Context(), id)
}

type auditLog struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	Email      string    `json:"email"`
	ServerName string    `json:"server_name"`
	RuleName   string    `json:"rule_name"`
	Count      int32     `json:"count"`
	LastAt     time.Time `json:"last_at"`
}

func (h *Handler) listAuditLogs(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	total, err := h.Store.CountAuditLogs(c.Request.Context())
	if err != nil {
		return nil, err
	}
	rows, err := h.Store.ListAuditLogs(c.Request.Context(), db.ListAuditLogsParams{Limit: page.Limit, Offset: page.Offset})
	if err != nil {
		return nil, err
	}
	items := make([]auditLog, len(rows))
	for i, r := range rows {
		items[i] = auditLog(r)
	}
	return httpx.List[auditLog]{Items: items, Total: total}, nil
}

func bindWithID[T any](c *gin.Context) (id int64, in T, err error) {
	if id, err = httpx.ID(c); err != nil {
		return id, in, err
	}
	in, err = httpx.Bind[T](c)
	return id, in, err
}

func newID(id int64, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return gin.H{"id": id}, nil
}
