package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

func (h *Handler) register(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.RegisterInput](c)
	if err != nil {
		return nil, err
	}
	return h.Accounts.Register(c.Request.Context(), in, session.ClientOf(c))
}

func (h *Handler) sendEmailCode(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Purpose      service.CodePurpose `json:"purpose"`
		Email        string              `json:"email"`
		CaptchaToken string              `json:"captcha_token"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.SendCode(c.Request.Context(), req.Purpose, req.Email, req.CaptchaToken, session.ClientOf(c))
}

func (h *Handler) resetPassword(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.ResetPasswordInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.ResetPassword(c.Request.Context(), in, session.ClientOf(c))
}

func (h *Handler) sendLoginLink(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Email        string `json:"email"`
		Redirect     string `json:"redirect"`
		CaptchaToken string `json:"captcha_token"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.SendLoginLink(c.Request.Context(), req.Email, req.Redirect, req.CaptchaToken, session.ClientOf(c))
}

func (h *Handler) tokenLogin(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Token string `json:"token"`
	}](c)
	if err != nil {
		return nil, err
	}
	return h.Accounts.LoginWithToken(c.Request.Context(), req.Token, session.ClientOf(c))
}

func (h *Handler) quickLogin(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Redirect string `json:"redirect"`
	}](c)
	if err != nil {
		return nil, err
	}
	path, expiresAt, err := h.Accounts.QuickLogin(c.Request.Context(), session.ActorOf(c), req.Redirect)
	if err != nil {
		return nil, err
	}
	return gin.H{"path": path, "expires_at": expiresAt}, nil
}

type profile struct {
	ID            int64     `json:"id"`
	Email         string    `json:"email"`
	Balance       int64     `json:"balance"`
	RemindExpire  bool      `json:"remind_expire"`
	RemindTraffic bool      `json:"remind_traffic"`
	CreatedAt     time.Time `json:"created_at"`
}

func (h *Handler) profile(c *gin.Context) (any, error) {
	u := session.Current(c)
	return profile{u.ID, u.Email, u.Balance, u.RemindExpire, u.RemindTraffic, u.CreatedAt}, nil
}

func (h *Handler) setReminders(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Expire  bool `json:"remind_expire"`
		Traffic bool `json:"remind_traffic"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.SetReminders(c.Request.Context(), session.Current(c).ID, req.Expire, req.Traffic)
}
