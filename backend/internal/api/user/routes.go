// Package user 注册用户端接口。
package user

import (
	"cmp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/online"
	"goboard/internal/service"
)

type Handler struct {
	Accounts    *service.Accounts
	Orders      *service.Orders
	Payments    *service.Payments
	Settings    *service.SettingsStore
	Stats       *service.Stats
	Plans       *service.Subscriptions
	Tracker     *online.Tracker
	Notices     *service.Notices
	Knowledge   *service.Knowledge
	Tickets     *service.Tickets
	Invites     *service.Invites
	Commissions *service.Commissions
	Withdrawals *service.Withdrawals
	GiftCards   *service.GiftCards
	TelegramBot *service.TelegramBot
	Telegram    *service.Telegram
}

// Register 注册用户端路由。登录前必须访问的接口注册在 r 上，其余都挂在 private 上。
func (h *Handler) Register(r *gin.RouterGroup) {
	s := &session.Handler{Audience: auth.AudienceUser, Accounts: h.Accounts}
	r.GET("/config", httpx.Handler(h.config).Gin)
	r.GET("/plans/public", httpx.Handler(h.listPublicPlans).Gin)
	r.POST("/auth/login", httpx.Handler(s.Login).Gin)
	r.POST("/auth/register", httpx.Handler(h.register).Gin)
	r.POST("/auth/email-code", httpx.Handler(h.sendEmailCode).Gin)
	r.POST("/auth/reset-password", httpx.Handler(h.resetPassword).Gin)
	r.POST("/auth/mail-link", httpx.Handler(h.sendLoginLink).Gin)
	r.POST("/auth/token-login", httpx.Handler(h.tokenLogin).Gin)
	r.POST("/telegram/webhook", httpx.Handler(h.telegramWebhook).Gin)
	r.POST("/auth/invite-visit", httpx.Handler(h.visitInvite).Gin)

	// 由支付平台调用，凭签名识别
	r.GET("/payments/notify/:token", h.notifyPayment)
	r.POST("/payments/notify/:token", h.notifyPayment)

	private := r.Group("", s.Require)
	private.GET("/config/private", httpx.Handler(h.privateConfig).Gin)
	s.Register(private)
	private.POST("/auth/quick-login", httpx.Handler(h.quickLogin).Gin)
	private.GET("/profile", httpx.Handler(h.profile).Gin)
	private.PUT("/reminders", httpx.Handler(h.setReminders).Gin)
	private.GET("/subscription", httpx.Handler(h.subscription).Gin)
	private.POST("/subscription/reset", httpx.Handler(h.resetSubscription).Gin)
	private.GET("/plans", httpx.Handler(h.listPlans).Gin)
	private.GET("/plans/:id", httpx.Handler(h.getPlan).Gin)
	private.GET("/orders", httpx.Handler(h.listOrders).Gin)
	private.POST("/orders", httpx.Handler(h.createOrder).Gin)
	private.POST("/orders/preview", httpx.Handler(h.previewOrder).Gin)
	private.GET("/orders/:no", httpx.Handler(h.getOrder).Gin)
	private.GET("/orders/:no/status", httpx.Handler(h.orderStatus).Gin)
	private.POST("/orders/:no/cancel", httpx.Handler(h.cancelOrder).Gin)
	private.GET("/orders/:no/payments", httpx.Handler(h.listOrderPayments).Gin)
	private.POST("/orders/:no/pay", httpx.Handler(h.payOrder).Gin)
	private.POST("/gift-cards/check", httpx.Handler(h.checkGiftCard).Gin)
	private.POST("/gift-cards/redeem", httpx.Handler(h.redeemGiftCard).Gin)
	private.GET("/gift-cards/history", httpx.Handler(h.listGiftHistory).Gin)
	private.GET("/servers", httpx.Handler(h.servers).Gin)
	private.GET("/traffic", httpx.Handler(h.traffic).Gin)
	private.GET("/notices", httpx.Handler(h.listNotices).Gin)
	private.GET("/notices/popup", httpx.Handler(h.listPopups).Gin)
	private.GET("/notices/:id", httpx.Handler(h.getNotice).Gin)
	private.GET("/knowledge", httpx.Handler(h.listKnowledge).Gin)
	private.GET("/knowledge/:id", httpx.Handler(h.getKnowledge).Gin)
	private.GET("/telegram", httpx.Handler(h.telegram).Gin)
	private.POST("/telegram/bind-code", httpx.Handler(h.createTelegramBinding).Gin)
	private.DELETE("/telegram", httpx.Handler(h.unbindTelegram).Gin)
	private.GET("/tickets", httpx.Handler(h.listTickets).Gin)
	private.POST("/tickets", httpx.Handler(h.createTicket).Gin)
	private.GET("/tickets/unread", httpx.Handler(h.countUnreadTickets).Gin)
	private.GET("/tickets/:id", httpx.Handler(h.getTicket).Gin)
	private.POST("/tickets/:id/reply", httpx.Handler(h.replyTicket).Gin)
	private.POST("/tickets/:id/close", httpx.Handler(h.closeTicket).Gin)
	private.GET("/invites", httpx.Handler(h.inviteOverview).Gin)
	private.POST("/invites", httpx.Handler(h.createInviteCode).Gin)
	private.GET("/commissions", httpx.Handler(h.listCommissions).Gin)
	private.POST("/commissions/transfer", httpx.Handler(h.transferCommission).Gin)
	private.GET("/withdrawals", httpx.Handler(h.listWithdrawals).Gin)
	private.POST("/withdrawals", httpx.Handler(h.requestWithdrawal).Gin)
}

type subscription struct {
	Status        service.UserStatus `json:"status"`
	PlanID        *int64             `json:"plan_id"`
	PlanName      *string            `json:"plan_name"`
	Upload        int64              `json:"upload"`
	Download      int64              `json:"download"`
	TrafficLimit  int64              `json:"traffic_limit"`
	ExpiredAt     *time.Time         `json:"expired_at"`
	NextResetAt   *time.Time         `json:"next_reset_at"`
	SpeedLimit    *int32             `json:"speed_limit"`
	DeviceLimit   *int32             `json:"device_limit"`
	OnlineDevices int                `json:"online_devices"`
	Balance       int64              `json:"balance"`
	// SubscribeURL 是完整地址；没有设置网址时只有路径，由前端补上当前域名
	SubscribeURL string `json:"subscribe_url"`
}

func (h *Handler) subscription(c *gin.Context) (any, error) {
	u := session.Current(c)
	name, err := h.Accounts.PlanName(c.Request.Context(), u)
	if err != nil {
		return nil, err
	}
	out := subscription{
		Status: service.StatusOf(u, time.Now()), PlanID: u.PlanID, Upload: u.Upload, Download: u.Download, TrafficLimit: u.TrafficLimit,
		ExpiredAt: u.ExpiredAt, NextResetAt: u.NextResetAt, SpeedLimit: u.SpeedLimit, DeviceLimit: u.DeviceLimit,
		OnlineDevices: h.Tracker.Devices(u.ID), Balance: u.Balance, SubscribeURL: h.subscribeURL(u.SubscribeToken),
	}
	if name != "" {
		out.PlanName = &name
	}
	return out, nil
}

func (h *Handler) subscribeURL(token string) string {
	settings := h.Settings.Get()
	return cmp.Or(settings.SubscribeURL(token), settings.SubscribePath(token))
}

func (h *Handler) resetSubscription(c *gin.Context) (any, error) {
	type request struct {
		// UnbindTelegram 没有传时为 true
		UnbindTelegram *bool `json:"unbind_telegram"`
	}
	var req request
	// 请求体可以为空
	if c.Request.ContentLength != 0 {
		var err error
		if req, err = httpx.Bind[request](c); err != nil {
			return nil, err
		}
	}
	unbind := req.UnbindTelegram == nil || *req.UnbindTelegram
	token, err := h.Accounts.ResetSubscription(c.Request.Context(), session.ActorOf(c), session.Current(c).ID, unbind)
	if err != nil {
		return nil, err
	}
	return gin.H{"subscribe_url": h.subscribeURL(token)}, nil
}

type server struct {
	ID       int64         `json:"id"`
	Name     string        `json:"name"`
	Protocol node.Protocol `json:"protocol"`
	Tags     billing.Tags  `json:"tags"`
	// RatePercent 是此刻生效的倍率，BaseRatePercent 是不在任何时段内时的倍率
	RatePercent     int32           `json:"rate_percent"`
	BaseRatePercent int32           `json:"base_rate_percent"`
	RateRanges      node.RateRanges `json:"rate_ranges"`
	Online          bool            `json:"online"`
}

type servers struct {
	// UTCOffset 是服务器时区与 UTC 相差的分钟数，倍率时段按服务器时区划分
	UTCOffset int      `json:"utc_offset"`
	Servers   []server `json:"servers"`
}

func (h *Handler) servers(c *gin.Context) (any, error) {
	rows, err := h.Plans.Servers(c.Request.Context(), session.Current(c))
	if err != nil {
		return nil, err
	}
	now := time.Now()
	_, offset := now.Zone()
	out := servers{UTCOffset: offset / 60, Servers: make([]server, len(rows))}
	for i, s := range rows {
		out.Servers[i] = server{
			ID: s.ID, Name: s.Name, Protocol: s.Protocol, Tags: s.Tags, RatePercent: s.RateRanges.At(now, s.RatePercent),
			BaseRatePercent: s.RatePercent, RateRanges: s.RateRanges,
			Online: h.Tracker.Server(service.ServiceID(&s)).State != online.Offline,
		}
	}
	return out, nil
}

type usage struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
	Charged  int64 `json:"charged"`
}

type rateUsage struct {
	RatePercent int32 `json:"rate_percent"`
	usage
}

// traffic 是一天的流量，Rates 按计费倍率拆分。
type traffic struct {
	Date string `json:"date"`
	usage
	Rates []rateUsage `json:"rates"`
}

func (h *Handler) traffic(c *gin.Context) (any, error) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || days < 1 || days > 90 {
		return nil, httpx.Invalid("天数应在 1 到 90 之间")
	}
	rows, err := h.Stats.User(c.Request.Context(), session.Current(c).ID, days)
	if err != nil {
		return nil, err
	}
	out := []traffic{}
	for _, r := range rows {
		date := r.Date.Format(time.DateOnly)
		if len(out) == 0 || out[len(out)-1].Date != date {
			out = append(out, traffic{Date: date})
		}
		day := &out[len(out)-1]
		day.Upload += r.Upload
		day.Download += r.Download
		day.Charged += r.Charged
		day.Rates = append(day.Rates, rateUsage{r.RatePercent, usage{r.Upload, r.Download, r.Charged}})
	}
	return out, nil
}
