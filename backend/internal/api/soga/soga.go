// Package soga 实现 soga-v1 webapi，请求与响应格式由节点程序决定。
package soga

import (
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

const (
	maxBodyBytes = 16 << 20
	// maxItems 限制单次上报的条数，体积很小的空对象解码后会占用几十倍内存
	maxItems = 200_000
)

type Handler struct {
	nodes   *service.Nodes
	loads   *service.Loads
	tracker *online.Tracker
	limits  configLimits

	mu    sync.Mutex
	slots map[reportKey]chan struct{}
}

type reportKey struct {
	serverID int64
	route    string
}

const (
	// 每个节点每种上报的并发数与排队时间，避免单个节点占满内存和数据库连接
	reportConcurrency = 2
	reportWait        = 10 * time.Second
)

func NewHandler(nodes *service.Nodes, loads *service.Loads, tracker *online.Tracker) *Handler {
	return &Handler{nodes: nodes, loads: loads, tracker: tracker, limits: newConfigLimits(), slots: map[reportKey]chan struct{}{}}
}

func (h *Handler) Register(r *gin.Engine) {
	h.registerConfig(r)
	g := r.Group("/soga/api/v1", h.authenticate)
	g.GET("/node", h.get(func(_ *gin.Context, s *db.Server) (*service.Payload, error) {
		return h.nodes.Config(s)
	}))
	g.GET("/users", h.get(func(c *gin.Context, s *db.Server) (*service.Payload, error) {
		h.tracker.Pulled(s.ID)
		return h.nodes.Users(c.Request.Context(), s)
	}))
	g.GET("/audit_rules", h.get(func(c *gin.Context, s *db.Server) (*service.Payload, error) {
		return h.nodes.AuditRules(c.Request.Context(), s)
	}))
	g.GET("/white_list", h.get(func(c *gin.Context, s *db.Server) (*service.Payload, error) {
		return h.nodes.WhiteList(c.Request.Context(), s)
	}))
	g.POST("/traffic", h.limitReports, h.postList(func(c *gin.Context, s *db.Server, items []service.Traffic) error {
		h.tracker.Pushed(s.ID)
		return h.nodes.AddTraffic(c.Request.Context(), s, items)
	}))
	g.POST("/alive_ip", h.limitReports, h.postList(func(c *gin.Context, s *db.Server, items []service.AliveIP) error {
		return h.nodes.SetAlive(c.Request.Context(), s, items)
	}))
	g.POST("/audit_log", h.limitReports, h.postList(func(c *gin.Context, s *db.Server, events []service.AuditEvent) error {
		return h.nodes.AddAuditEvents(c.Request.Context(), s, events)
	}))
	g.POST("/status", h.limitReports, h.post(decodeJSON[status], h.status))
}

const serverKey = "server"

func (h *Handler) authenticate(c *gin.Context) {
	id, _ := strconv.ParseInt(c.GetHeader("NODE-ID"), 10, 32)
	server, err := h.nodes.Authenticate(c.Request.Context(), int32(id), c.GetHeader("API-KEY"), node.Protocol(c.GetHeader("NODE-TYPE")))
	switch {
	case err == nil:
		c.Set(serverKey, server)
	case h.nodes.IsRejected(err):
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": 1, "message": "unauthorized"})
	default:
		fail(c, err)
	}
}

func fail(c *gin.Context, err error) {
	slog.ErrorContext(c.Request.Context(), "节点请求处理失败", "route", c.FullPath(), "node", c.GetHeader("NODE-ID"), "err", err)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": 1, "message": "internal error"})
}

func (h *Handler) get(load func(*gin.Context, *db.Server) (*service.Payload, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, err := load(c, c.MustGet(serverKey).(*db.Server))
		if err != nil {
			fail(c, err)
			return
		}
		respond(c, p, "application/json; charset=utf-8")
	}
}

// matchETag 使用弱比较：反向代理压缩响应时会给 ETag 加上 W/ 前缀。
func matchETag(header, etag string) bool {
	for candidate := range strings.SplitSeq(header, ",") {
		if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == etag {
			return true
		}
	}
	return false
}

func (h *Handler) limitReports(c *gin.Context) {
	key := reportKey{c.MustGet(serverKey).(*db.Server).ID, c.FullPath()}
	h.mu.Lock()
	slot := h.slots[key]
	if slot == nil {
		slot = make(chan struct{}, reportConcurrency)
		h.slots[key] = slot
	}
	h.mu.Unlock()

	timeout := time.NewTimer(reportWait)
	defer timeout.Stop()
	select {
	case slot <- struct{}{}:
		defer func() { <-slot }()
		c.Next()
	case <-timeout.C:
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"code": 1, "message": "busy"})
	case <-c.Request.Context().Done():
		c.Abort()
	}
}

func decodeJSON[T any](dec *json.Decoder) (v T, err error) {
	err = dec.Decode(&v)
	return v, err
}

// decodeList 逐条解码数组，超过条数上限立即停止。
func decodeList[T any](dec *json.Decoder) ([]T, error) {
	if token, err := dec.Token(); err != nil || token != json.Delim('[') {
		return nil, service.ErrInvalidReport
	}
	var items []T
	for dec.More() {
		if len(items) == maxItems {
			return nil, service.ErrInvalidReport
		}
		var item T
		if err := dec.Decode(&item); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	_, err := dec.Token()
	return items, err
}

func (h *Handler) postList[T any](handle func(*gin.Context, *db.Server, []T) error) gin.HandlerFunc {
	return h.post(decodeList[T], handle)
}

func (h *Handler) post[T any](decode func(*json.Decoder) (T, error), handle func(*gin.Context, *db.Server, T) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
		body, err := decode(json.NewDecoder(c.Request.Body))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "invalid body"})
			return
		}
		// 等待请求体期间密钥可能已经更换，节点可能已经停用或更换权限组
		if h.authenticate(c); c.IsAborted() {
			return
		}
		err = handle(c, c.MustGet(serverKey).(*db.Server), body)
		switch {
		case err == nil:
			c.JSON(http.StatusOK, gin.H{"code": 0, "message": ""})
		case errors.Is(err, service.ErrInvalidReport):
			c.JSON(http.StatusBadRequest, gin.H{"code": 1, "message": "invalid data"})
		default:
			fail(c, err)
		}
	}
}

type usage struct {
	Total uint64 `json:"total"`
	Used  uint64 `json:"used"`
}

type status struct {
	CPU    float64 `json:"cpu"`
	Mem    usage   `json:"mem"`
	Swap   usage   `json:"swap"`
	Disk   usage   `json:"disk"`
	Uptime uint64  `json:"uptime"`
}

func (h *Handler) status(_ *gin.Context, server *db.Server, s status) error {
	// 前端用双精度数解析，超出安全整数范围的值没有意义
	const maxSafe = 1 << 53
	for _, v := range []uint64{s.Mem.Total, s.Mem.Used, s.Swap.Total, s.Swap.Used, s.Disk.Total, s.Disk.Used, s.Uptime} {
		if v > maxSafe {
			return service.ErrInvalidReport
		}
	}
	status := online.Status{
		CPU:     math.Min(math.Max(s.CPU, 0), 100),
		MemUsed: s.Mem.Used, MemTotal: s.Mem.Total,
		SwapUsed: s.Swap.Used, SwapTotal: s.Swap.Total,
		DiskUsed: s.Disk.Used, DiskTotal: s.Disk.Total,
		Uptime: s.Uptime,
	}
	h.tracker.SetStatus(server.ID, status)
	h.loads.Record(server, status)
	return nil
}
