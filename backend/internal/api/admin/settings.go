package admin

import (
	"encoding/json"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) getSettings(*gin.Context) (any, error) {
	return struct {
		*service.Settings
		// Hosted 为 false 时页面由其他程序提供，后台路径等设置不起作用
		Hosted bool `json:"hosted"`
		// BackupAvailable 为 false 时没有设置备份目录
		BackupAvailable bool `json:"backup_available"`
		// ServerTime 带有服务器的时区，自动备份的时间以它为准
		ServerTime string `json:"server_time"`
	}{h.Settings.Get(), h.Settings.Hosted(), h.Backups.Available(), time.Now().Format(time.RFC3339)}, nil
}

func (h *Handler) updateSettings(c *gin.Context) (any, error) {
	raw, err := httpx.Bind[json.RawMessage](c)
	if err != nil {
		return nil, err
	}
	name := c.Param("group")
	check := func(old, next *service.Settings) error {
		return next.CheckAdminAccess(old, c.Request.Host, h.Settings.Hosted())
	}
	if err := h.Settings.UpdateBy(c.Request.Context(), session.ActorOf(c), name, raw, check); err != nil {
		return nil, err
	}
	return h.Settings.Get().Group(name), nil
}

// requireAdminHost 使管理端接口在后台域名以外与不存在的地址相同。
func (h *Handler) requireAdminHost(c *gin.Context) {
	if !h.Settings.Get().Safe.AllowsAdmin(c.Request.Host) {
		httpx.Abort(c, httpx.ErrNotFound)
	}
}
