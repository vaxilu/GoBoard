package admin

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/service"
)

// server 中子节点的协议、倍率、限速和在线信息来自父节点。
type server struct {
	ID          int64           `json:"id"`
	NodeID      *int32          `json:"node_id"`
	ParentID    *int64          `json:"parent_id"`
	Name        string          `json:"name"`
	Protocol    node.Protocol   `json:"protocol"`
	Host        string          `json:"host"`
	Port        int32           `json:"port"`
	RatePercent int32           `json:"rate_percent"`
	RateRanges  node.RateRanges `json:"rate_ranges"`
	// CurrentRatePercent 是此刻生效的倍率
	CurrentRatePercent int32        `json:"current_rate_percent"`
	SpeedLimit         *int32       `json:"speed_limit"`
	Visible            bool         `json:"visible"`
	Enabled            bool         `json:"enabled"`
	Tags               billing.Tags `json:"tags"`
	GroupIDs           []int64      `json:"group_ids"`

	Upload          int64      `json:"upload"`
	Download        int64      `json:"download"`
	TrafficLimit    *int64     `json:"traffic_limit"`
	StopOnLimit     bool       `json:"stop_on_limit"`
	TrafficResetDay *int32     `json:"traffic_reset_day"`
	TrafficResetAt  *time.Time `json:"traffic_reset_at"`

	State       online.State   `json:"state"`
	LastSeenAt  *time.Time     `json:"last_seen_at"`
	LastPullAt  *time.Time     `json:"last_pull_at"`
	LastPushAt  *time.Time     `json:"last_push_at"`
	OnlineUsers int            `json:"online_users"`
	Status      *online.Status `json:"status"`
}

type serverDetail struct {
	server
	Config node.Config `json:"config"`
	Client node.Client `json:"client"`
	// APIKey 是系统设置中的对接密钥，它和 ConfigToken 只有父节点或独立节点才有
	APIKey string `json:"api_key,omitempty"`
	// ConfigToken 是路由与 DNS 配置地址中的令牌
	ConfigToken string `json:"config_token,omitempty"`
}

func (h *Handler) newServer(s *service.Server) server {
	info := h.Tracker.Server(service.ServiceID(&s.Server))
	out := server{
		ID: s.ID, NodeID: s.NodeID, ParentID: s.ParentID, Name: s.Name, Protocol: s.Protocol, Host: s.Host, Port: s.Port,
		RatePercent: s.RatePercent, RateRanges: s.RateRanges, CurrentRatePercent: s.RateRanges.At(time.Now(), s.RatePercent),
		SpeedLimit: s.SpeedLimit, Visible: s.Visible, Enabled: s.Enabled, Tags: s.Tags, GroupIDs: s.GroupIDs,
		Upload: s.Upload, Download: s.Download, TrafficLimit: s.TrafficLimit, StopOnLimit: s.StopOnLimit,
		TrafficResetDay: s.TrafficResetDay, TrafficResetAt: s.TrafficResetAt,
		State: info.State, LastSeenAt: info.LastSeen, LastPullAt: info.LastPull, LastPushAt: info.LastPush,
		OnlineUsers: info.OnlineUsers, Status: info.Status,
	}
	if out.GroupIDs == nil {
		out.GroupIDs = []int64{}
	}
	return out
}

func (h *Handler) listServers(c *gin.Context) (any, error) {
	rows, err := h.Catalog.Servers(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]server, len(rows))
	for i := range rows {
		out[i] = h.newServer(&rows[i])
	}
	return out, nil
}

func (h *Handler) serverByID(c *gin.Context, id int64) (any, error) {
	s, err := h.Catalog.Server(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	out := serverDetail{server: h.newServer(s), Config: s.Config, Client: s.Client}
	if s.ParentID == nil {
		out.APIKey, out.ConfigToken = string(h.Settings.Get().Server.NodeKey), s.ConfigToken
	}
	return out, nil
}

func (h *Handler) getServer(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.serverByID(c, id)
}

func (h *Handler) createServer(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ServerInput](c)
	if err != nil {
		return nil, err
	}
	id, err := h.Catalog.CreateServer(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return h.serverByID(c, id)
}

func (h *Handler) copyServer(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	copied, err := h.Catalog.CopyServer(c.Request.Context(), session.ActorOf(c), id)
	if err != nil {
		return nil, err
	}
	return h.serverByID(c, copied)
}

func (h *Handler) updateServer(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.ServerInput](c)
	if err != nil {
		return nil, err
	}
	if err := h.Catalog.UpdateServer(c.Request.Context(), id, in); err != nil {
		return nil, err
	}
	return h.serverByID(c, id)
}

func (h *Handler) deleteServer(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.DeleteServers(c.Request.Context(), service.ServerBatch{IDs: []int64{id}})
}

func (h *Handler) sortServers(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ServerBatch](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.SortServers(c.Request.Context(), in.IDs)
}

func (h *Handler) batchUpdateServers(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ServerPatch](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.BatchUpdateServers(c.Request.Context(), in)
}

func (h *Handler) batchDeleteServers(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ServerBatch](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.DeleteServers(c.Request.Context(), in)
}

func (h *Handler) batchResetServerTraffic(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ServerBatch](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Catalog.ClearServersTraffic(c.Request.Context(), in)
}

func (h *Handler) resetServerConfigToken(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	token, err := h.Catalog.ResetServerConfigToken(c.Request.Context(), session.ActorOf(c), id)
	if err != nil {
		return nil, err
	}
	return gin.H{"config_token": token}, nil
}

// serverLoads 返回节点的负载，子节点使用父节点的。
func (h *Handler) serverLoads(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	s, err := h.Catalog.Server(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	return h.Loads.Server(c.Request.Context(), service.ServiceID(&s.Server), loadHours(c))
}

// loadHours 读取负载的时间范围，不正确时返回 0，由 Loads 拒绝。
func loadHours(c *gin.Context) int {
	hours, _ := strconv.Atoi(c.DefaultQuery("hours", "1"))
	return hours
}

// generateKeys 按 kind 生成一组密钥，不保存。param 的含义见 node.KeyKind.Generate。
func (h *Handler) generateKeys(c *gin.Context) (any, error) {
	return node.KeyKind(c.Query("kind")).Generate(c.Query("param"))
}
