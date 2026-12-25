package user

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
)

// maxTelegramUpdate 远大于一条文字消息及其回复的消息。
const maxTelegramUpdate = 256 << 10

func (h *Handler) telegramWebhook(c *gin.Context) (any, error) {
	authenticate := func() error {
		return h.TelegramBot.Authenticate(c.GetHeader("X-Telegram-Bot-Api-Secret-Token"), c.ClientIP())
	}
	if err := authenticate(); err != nil {
		return nil, err
	}
	// 没有收完的内容由 Receive 当作无法识别的 update 忽略
	body, _ := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, maxTelegramUpdate))
	// 等待请求体期间密钥可能已经更换
	if err := authenticate(); err != nil {
		return nil, err
	}
	return nil, h.Telegram.Receive(c.Request.Context(), bytes.NewReader(body))
}

type telegram struct {
	// BotUsername 为空时不能绑定
	BotUsername string `json:"bot_username"`
	// TelegramID 是已绑定的账号，未绑定时为 null
	TelegramID *int64 `json:"telegram_id"`
}

func (h *Handler) telegram(c *gin.Context) (any, error) {
	return telegram{h.TelegramBot.Username(), session.Current(c).TelegramID}, nil
}

type telegramBinding struct {
	URL       string    `json:"url"`
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *Handler) createTelegramBinding(c *gin.Context) (any, error) {
	binding, err := h.Telegram.CreateBinding(c.Request.Context(), session.ActorOf(c))
	if err != nil {
		return nil, err
	}
	return telegramBinding(*binding), nil
}

func (h *Handler) unbindTelegram(c *gin.Context) (any, error) {
	return nil, h.Accounts.UnbindTelegram(c.Request.Context(), session.Current(c).ID)
}
