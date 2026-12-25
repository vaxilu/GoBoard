package admin

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

// unloggedBodies 中的接口整体不记录请求体：其中的密钥不一定能按键名识别，或者是与用户的对话。
// 提现的备注可能含有收款账号，它保存在提现记录中。
var unloggedBodies = []string{"/settings", "/payments", "/outbounds", "/tickets", "/withdrawals"}

// readOnlyRoutes 中的接口用 POST 提交，但不修改数据。
var readOnlyRoutes = []string{"/users/summary"}

// logWrites 记录管理员的修改操作，记录失败不影响请求。
func (h *Handler) logWrites(c *gin.Context) {
	route := strings.TrimPrefix(c.FullPath(), h.basePath)
	if c.Request.Method == http.MethodGet || slices.Contains(readOnlyRoutes, route) {
		return
	}
	var body bytes.Buffer
	if !slices.ContainsFunc(unloggedBodies, func(prefix string) bool { return strings.HasPrefix(route, prefix) }) {
		// 处理函数读取时顺带保存，长度由 httpx.Handler 限制
		original := c.Request.Body
		c.Request.Body = struct {
			io.Reader
			io.Closer
		}{io.TeeReader(original, &body), original}
	}
	// 处理函数崩溃时 Status 尚未写入
	status := http.StatusInternalServerError
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Request.Context()), 5*time.Second)
		defer cancel()
		// 格式不正确的请求没有修改数据，键名也可能是任意内容，无法按键名遮盖
		if status == http.StatusBadRequest {
			body.Reset()
		}
		err := h.Logs.Record(ctx, service.AdminAction{
			Admin: session.Current(c), IP: c.ClientIP(), Method: c.Request.Method, Route: route,
			Path: c.Request.URL.Path, Status: status, Body: body.Bytes(),
		})
		if err != nil {
			slog.ErrorContext(ctx, "记录管理操作失败", "admin", session.Current(c).ID, "ip", c.ClientIP(),
				"method", c.Request.Method, "path", c.Request.URL.Path, "status", status, "err", err)
		}
	}()
	c.Next()
	status = c.Writer.Status()
}

type adminLog struct {
	ID          int64     `json:"id"`
	AdminID     int64     `json:"admin_id"`
	AdminEmail  string    `json:"admin_email"`
	IP          string    `json:"ip"`
	Method      string    `json:"method"`
	Route       string    `json:"route"`
	Path        string    `json:"path"`
	Status      int32     `json:"status"`
	RequestBody string    `json:"request_body"`
	CreatedAt   time.Time `json:"created_at"`
}

func (h *Handler) listAdminLogs(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.AdminLogFilter{Method: c.Query("method"), Query: c.Query("q")}
	if s := c.Query("admin_id"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, httpx.Invalid("管理员不正确")
		}
		filter.AdminID = &id
	}
	if filter.From, err = queryTime(c, "from"); err != nil {
		return nil, err
	}
	if filter.To, err = queryTime(c, "to"); err != nil {
		return nil, err
	}
	rows, total, err := h.Logs.List(c.Request.Context(), filter, page)
	if err != nil {
		return nil, err
	}
	items := make([]adminLog, len(rows))
	for i, r := range rows {
		items[i] = adminLog{
			ID: r.ID, AdminID: r.AdminID, AdminEmail: r.AdminEmail, IP: r.Ip, Method: r.Method, Route: r.Route,
			Path: r.Path, Status: r.Status, RequestBody: r.RequestBody, CreatedAt: r.CreatedAt,
		}
	}
	return httpx.List[adminLog]{Items: items, Total: total}, nil
}

// queryTime 读取 RFC 3339 格式的时间参数，没有时返回 nil。
func queryTime(c *gin.Context, name string) (*time.Time, error) {
	s := c.Query(name)
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, httpx.Invalid("时间格式不正确")
	}
	return &t, nil
}
