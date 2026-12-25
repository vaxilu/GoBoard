package soga

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/ratelimit"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

const (
	// configPerToken 是每个令牌每分钟的请求数。soga 每分钟拉取路由与 DNS 各一次，留出重启和多个进程的余量
	configPerToken = 30
	// 每分钟用不存在的令牌请求的次数上限
	unknownPerIP, unknownPerNetwork = 60, 300
)

// configLimits 限制配置地址的请求。
type configLimits struct {
	tokens  *ratelimit.Limiter
	unknown *ratelimit.Visitors
}

func newConfigLimits() configLimits {
	return configLimits{ratelimit.New(configPerToken, time.Minute), ratelimit.NewVisitors(unknownPerIP, unknownPerNetwork, time.Minute)}
}

func (h *Handler) registerConfig(r *gin.Engine) {
	for file, contentType := range map[service.ConfigFile]string{
		service.RoutesFile: "application/toml; charset=utf-8", service.DNSFile: "application/yaml; charset=utf-8",
	} {
		r.GET("/soga/config/nodes/:token/"+string(file), h.configFile(h.nodes.ConfigServer, file, contentType))
		r.GET("/soga/config/machines/:token/"+string(file), h.configFile(h.nodes.ConfigMachine, file, contentType))
	}
}

// configFile 输出 soga 从网址加载的配置。soga v2 不检查状态码，会把错误内容也当作配置解析，
// 因此错误只返回一个单词：它不是正确的 TOML，也不是 soga 能接受的 YAML，soga 会保留已有的配置。
// 日志中不能出现令牌，只记录路由。
func (h *Handler) configFile(owner func(context.Context, string) ([]db.Server, error), file service.ConfigFile, contentType string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip, token := c.ClientIP(), c.Param("token")
		if !h.limits.unknown.Take(ip) {
			c.String(http.StatusTooManyRequests, "limited")
			return
		}
		servers, err := owner(c.Request.Context(), token)
		if h.nodes.IsRejected(err) {
			c.String(http.StatusUnauthorized, "unauthorized")
			return
		}
		h.limits.unknown.Refund(ip)
		if err == nil && !h.limits.tokens.Take(token) {
			c.String(http.StatusTooManyRequests, "limited")
			return
		}
		var p *service.Payload
		if err == nil {
			p, err = h.nodes.ConfigBody(c.Request.Context(), servers, file)
		}
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "生成节点配置失败", "route", c.FullPath(), "err", err)
			c.String(http.StatusInternalServerError, "error")
			return
		}
		respond(c, p, contentType)
	}
}

// respond 返回内容，与客户端已有的相同时返回 304。
func respond(c *gin.Context, p *service.Payload, contentType string) {
	c.Header("ETag", p.ETag)
	if matchETag(c.GetHeader("If-None-Match"), p.ETag) {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, contentType, p.Body)
}
