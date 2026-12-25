package admin

import (
	"time"

	"github.com/gin-gonic/gin"
)

type telegramStatus struct {
	Registered  bool       `json:"registered"`
	Username    string     `json:"username"`
	URL         string     `json:"url"`
	Outdated    bool       `json:"outdated"`
	Rejected    bool       `json:"rejected"`
	Pending     int        `json:"pending"`
	LastError   string     `json:"last_error"`
	LastErrorAt *time.Time `json:"last_error_at"`
	Admins      int        `json:"admins"`
}

func (h *Handler) getTelegram(c *gin.Context) (any, error) {
	status, err := h.TelegramBot.Status(c.Request.Context())
	if err != nil {
		return nil, err
	}
	return telegramStatus(status), nil
}

func (h *Handler) registerTelegram(c *gin.Context) (any, error) {
	return nil, h.TelegramBot.Register(c.Request.Context())
}
