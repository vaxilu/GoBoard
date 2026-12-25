// Package session 提供两端流程相同的登录、当前账号、改密码、会话管理接口，以及登录校验。
package session

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type Handler struct {
	Audience auth.Audience
	Accounts *service.Accounts
}

const (
	userKey    = "user"
	sessionKey = "session"
)

// Require 只放行持有本端有效令牌的请求。
//
// 收完请求体才查询会话：否则可以先发送请求头，等会话注销或账号被封禁后再补完请求体，操作仍会执行。
// 令牌的签名在读取之前校验，没有登录过的访客不能占用内存。
func (h *Handler) Require(c *gin.Context) {
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		httpx.Abort(c, httpx.ErrUnauthorized)
		return
	}
	claims, err := h.Accounts.Claims(h.Audience, token)
	if err != nil {
		httpx.Abort(c, err)
		return
	}
	if err := httpx.ReadBody(c); err != nil {
		httpx.Abort(c, err)
		return
	}
	user, err := h.Accounts.Verify(c.Request.Context(), h.Audience, claims, c.ClientIP())
	if err != nil {
		httpx.Abort(c, err)
		return
	}
	c.Set(userKey, user)
	c.Set(sessionKey, claims.SessionID)
}

// Current 返回当前登录的账号，只能在 Require 保护的处理函数里调用。
func Current(c *gin.Context) *db.User {
	return c.MustGet(userKey).(*db.User)
}

// CurrentID 返回当前会话的编号，只能在 Require 保护的处理函数里调用。
func CurrentID(c *gin.Context) int64 { return c.GetInt64(sessionKey) }

// ActorOf 返回发起请求的会话，只能在 Require 保护的处理函数里调用。
func ActorOf(c *gin.Context) service.Actor {
	return service.Actor{UserID: Current(c).ID, SessionID: CurrentID(c)}
}

// ClientOf 返回发起请求的设备。
func ClientOf(c *gin.Context) service.Client {
	return service.Client{IP: c.ClientIP(), UserAgent: c.Request.UserAgent()}
}

func (h *Handler) Login(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.Accounts.Login(c.Request.Context(), h.Audience, req.Email, req.Password, ClientOf(c))
}

func (h *Handler) Profile(c *gin.Context) (any, error) {
	user := Current(c)
	return struct {
		ID        int64     `json:"id"`
		Email     string    `json:"email"`
		CreatedAt time.Time `json:"created_at"`
		// TelegramID 是绑定的 Telegram 账号，未绑定时为 null
		TelegramID *int64 `json:"telegram_id"`
	}{user.ID, user.Email, user.CreatedAt, user.TelegramID}, nil
}

func (h *Handler) ChangePassword(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
		// UnbindTelegram 表示同时解除绑定的 Telegram 账号，没有传时为 true
		UnbindTelegram *bool `json:"unbind_telegram"`
	}](c)
	if err != nil {
		return nil, err
	}
	unbind := req.UnbindTelegram == nil || *req.UnbindTelegram
	return h.Accounts.ChangePassword(c.Request.Context(), h.Audience, Current(c), req.Current, req.New, unbind, ClientOf(c))
}

type session struct {
	ID         int64     `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	Current    bool      `json:"current"`
}

func (h *Handler) List(c *gin.Context) (any, error) {
	rows, err := h.Accounts.Sessions(c.Request.Context(), h.Audience, Current(c).ID)
	if err != nil {
		return nil, err
	}
	out := make([]session, len(rows))
	for i, r := range rows {
		out[i] = session{r.ID, r.UserAgent, r.Ip, r.CreatedAt, r.LastSeenAt, r.ID == CurrentID(c)}
	}
	return out, nil
}

func (h *Handler) Revoke(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.RevokeSession(c.Request.Context(), h.Audience, Current(c).ID, id)
}

func (h *Handler) RevokeOthers(c *gin.Context) (any, error) {
	return nil, h.Accounts.RevokeOtherSessions(c.Request.Context(), h.Audience, Current(c).ID, CurrentID(c))
}

func (h *Handler) Logout(c *gin.Context) (any, error) {
	return nil, h.Accounts.Logout(c.Request.Context(), h.Audience, Current(c).ID, CurrentID(c))
}

// Register 注册需要登录的共用接口。
func (h *Handler) Register(private *gin.RouterGroup) {
	private.POST("/auth/logout", httpx.Handler(h.Logout).Gin)
	private.PUT("/password", httpx.Handler(h.ChangePassword).Gin)
	private.GET("/sessions", httpx.Handler(h.List).Gin)
	private.DELETE("/sessions", httpx.Handler(h.RevokeOthers).Gin)
	private.DELETE("/sessions/:id", httpx.Handler(h.Revoke).Gin)
}
