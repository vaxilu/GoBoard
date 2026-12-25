package admin

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type machine struct {
	ID int64 `json:"id"`
	service.MachineInput
	Servers []machineServer `json:"servers"`
	// Status 是最近一次上报的负载
	Status     *online.Status `json:"status"`
	LastSeenAt *time.Time     `json:"last_seen_at"`
	CreatedAt  time.Time      `json:"created_at"`
}

type machineServer struct {
	ID       int64         `json:"id"`
	NodeID   *int32        `json:"node_id"`
	Name     string        `json:"name"`
	Protocol node.Protocol `json:"protocol"`
	Enabled  bool          `json:"enabled"`
	// NeedsCert 表示 soga 需要配置证书才能提供该节点
	NeedsCert bool         `json:"needs_cert"`
	State     online.State `json:"state"`
}

type machineDetail struct {
	machine
	Token        string   `json:"token"`
	ConfigToken  string   `json:"config_token"`
	SkippedRules []string `json:"skipped_rules"`
}

// newMachine 用属于机器的节点的在线信息得到机器的状态。
func (h *Handler) newMachine(m *db.Machine, servers []db.Server) machine {
	out := machine{
		ID: m.ID, MachineInput: service.MachineInput{Name: m.Name, Notes: m.Notes, Enabled: m.Enabled},
		Servers: []machineServer{}, CreatedAt: m.CreatedAt,
	}
	for _, s := range servers {
		if s.MachineID == nil || *s.MachineID != m.ID {
			continue
		}
		info := h.Tracker.Server(s.ID)
		out.Servers = append(out.Servers, machineServer{
			ID: s.ID, NodeID: s.NodeID, Name: s.Name, Protocol: s.Protocol, Enabled: s.Enabled, State: info.State,
			NeedsCert: s.Config.UsesTLS(s.Protocol),
		})
		if info.LastSeen != nil && (out.LastSeenAt == nil || info.LastSeen.After(*out.LastSeenAt)) {
			out.LastSeenAt = info.LastSeen
			if info.Status != nil {
				out.Status = info.Status
			}
		}
	}
	return out
}

func (h *Handler) listMachines(c *gin.Context) (any, error) {
	rows, err := h.Store.ListMachines(c.Request.Context())
	if err != nil {
		return nil, err
	}
	servers, err := h.Store.ListServers(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]machine, len(rows))
	for i := range rows {
		out[i] = h.newMachine(&rows[i], servers)
	}
	return out, nil
}

func (h *Handler) getMachine(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	m, err := h.Machines.Get(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	return machineDetail{h.newMachine(&m.Machine, m.Servers), m.Token, m.ConfigToken, m.SkippedRules}, nil
}

func (h *Handler) createMachine(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.MachineInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Machines.Create(c.Request.Context(), session.ActorOf(c), in))
}

func (h *Handler) updateMachine(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.MachineInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Machines.Update(c.Request.Context(), id, in)
}

func (h *Handler) deleteMachine(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Machines.Delete(c.Request.Context(), id)
}

func (h *Handler) resetMachineToken(c *gin.Context) (any, error) {
	return resetToken(c, "token", h.Machines.ResetToken)
}

func (h *Handler) resetMachineConfigToken(c *gin.Context) (any, error) {
	return resetToken(c, "config_token", h.Machines.ResetConfigToken)
}

func resetToken(c *gin.Context, name string, reset func(context.Context, service.Actor, int64) (string, error)) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	token, err := reset(c.Request.Context(), session.ActorOf(c), id)
	if err != nil {
		return nil, err
	}
	return gin.H{name: token}, nil
}

func (h *Handler) machineLoads(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.Loads.Machine(c.Request.Context(), id, loadHours(c))
}
