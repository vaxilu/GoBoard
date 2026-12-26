// Package api 组装所有接口路由。
package api

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/admin"
	"goboard/internal/api/client"
	"goboard/internal/api/soga"
	"goboard/internal/api/user"
	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/queue"
	"goboard/internal/service"
	"goboard/internal/store"
)

// healthTimeout 使数据库没有响应时，健康检查仍能及时返回失败。
const healthTimeout = 3 * time.Second

// App 是组装好的应用。
type App struct {
	Handler     http.Handler
	Accounts    *service.Accounts
	Settings    *service.SettingsStore
	Resets      *service.Resets
	Orders      *service.Orders
	Payments    *service.Payments
	Catalog     *service.Catalog
	Jobs        *service.Jobs
	Scheduler   *service.Scheduler
	Mailer      *service.Mailer
	Captcha     *service.Captcha
	Loads       *service.Loads
	Tickets     *service.Tickets
	Commissions *service.Commissions
	Backups     *service.Backups
	System      *service.System
	TelegramBot *service.TelegramBot
	Nodes       *service.Nodes
	// TrafficQueue 需要先设置地址才会使用
	TrafficQueue *queue.Queue
}

// Run 执行后台任务，ctx 结束后等待执行中的任务再返回。
func (a *App) Run(ctx context.Context) {
	var running sync.WaitGroup
	running.Go(func() {
		a.Backups.Recover()
		a.Scheduler.Run(ctx)
	})
	running.Go(func() { a.Jobs.Run(ctx) })
	running.Go(func() { a.Backups.Run(ctx) })
	running.Go(func() { a.TrafficQueue.Run(ctx, a.Nodes.ChargeQueued) })
	running.Wait()
}

func New(ctx context.Context, s *store.Store, jwtSecret []byte, trustedProxies []string) (*App, error) {
	settings, err := service.NewSettingsStore(ctx, s)
	if err != nil {
		return nil, err
	}
	if err := settings.EnsureNodeKey(ctx); err != nil {
		return nil, err
	}
	if err := s.FillConfigTokens(ctx); err != nil {
		return nil, err
	}
	tracker := online.NewTracker(func() online.Intervals {
		s := settings.Get().Server
		return online.Intervals{Pull: time.Duration(s.PullInterval) * time.Second, Push: time.Duration(s.PushInterval) * time.Second}
	})
	resets := service.NewResets(s, settings)
	jobs, logs := service.NewJobs(s), service.NewAdminLogs(s)
	users := service.NewUsers(s, tracker)
	batches := service.NewUserBatches(s, users, settings, jobs)
	mailer, captcha := service.NewMailer(s, users, settings, jobs), service.NewCaptcha(settings)
	accounts, err := service.NewAccounts(s, service.AccountDeps{
		Tokens: auth.NewTokens(jwtSecret), Settings: settings, Resets: resets, Mailer: mailer, Jobs: jobs, Captcha: captcha,
	})
	if err != nil {
		return nil, err
	}
	catalog, stats := service.NewCatalog(s, settings, tracker), service.NewStats(s, tracker)
	routes, loads := service.NewRoutes(s), service.NewLoads(s)
	templates, err := service.NewSubscribeTemplates(ctx, s, settings)
	if err != nil {
		return nil, err
	}
	subscriptions := service.NewSubscriptions(s, settings, templates)
	orders := service.NewOrders(s, settings, resets, jobs)
	payments := service.NewPayments(s, settings, orders)
	notices, knowledge := service.NewNotices(s), service.NewKnowledge(s, settings)
	backups := service.NewBackups(settings)
	bot, err := service.NewTelegramBot(ctx, s, settings, jobs, tracker)
	if err != nil {
		return nil, err
	}
	tickets := service.NewTickets(s, settings, mailer, bot)
	telegram := service.NewTelegram(s, settings, bot, tickets, mailer)
	orders.OnPaymentReceived(bot.NotifyPayment)
	invites, commissions := service.NewInvites(s, settings), service.NewCommissions(s, settings)
	withdrawals := service.NewWithdrawals(s, settings, tickets)
	coupons, giftCards := service.NewCoupons(s), service.NewGiftCards(s, settings, resets)

	trafficQueue := &queue.Queue{}
	nodes := service.NewNodes(s, settings, tracker, routes, trafficQueue)

	scheduler := service.NewScheduler()
	scheduler.Every(time.Minute, "重置到期流量", func(ctx context.Context) error { return resets.RunDue(ctx, time.Now()) })
	scheduler.Every(time.Minute, "重置节点流量", func(ctx context.Context) error { return catalog.ResetDueServers(ctx, time.Now()) })
	scheduler.Every(time.Minute, "清理在线状态", func(context.Context) error {
		tracker.Purge()
		return nil
	})
	scheduler.Every(time.Minute, "保存节点负载", loads.Flush)
	scheduler.Every(service.LastOnlineInterval, "保存最后在线时间", nodes.SaveLastOnline)
	scheduler.Every(time.Minute, "恢复中断的任务", jobs.RecoverExpired)
	scheduler.Every(time.Minute, "取消超时订单", func(ctx context.Context) error { return orders.CancelOverdue(ctx, time.Now()) })
	scheduler.Every(time.Hour, "重试未开通的订单", func(ctx context.Context) error { return orders.RetryStuck(ctx, time.Now()) })
	scheduler.Every(time.Minute, "关闭无人回复的工单", func(ctx context.Context) error { return tickets.CloseIdle(ctx, time.Now()) })
	scheduler.Every(time.Minute, "检查离线节点", func(ctx context.Context) error { return bot.CheckServers(ctx, time.Now()) })
	scheduler.Every(time.Minute, "移除停用的 Telegram 机器人", bot.Retire)
	scheduler.Every(time.Hour, "清理 Telegram 记录", bot.Purge)
	scheduler.Every(time.Minute, "发放到期佣金", func(ctx context.Context) error { return commissions.PayDue(ctx, time.Now()) })
	scheduler.Every(time.Hour, "清理统计与审计日志", stats.Purge)
	scheduler.Every(time.Hour, "清理节点负载", loads.Purge)
	scheduler.Every(time.Hour, "清理操作日志", logs.Purge)
	scheduler.Every(time.Hour, "清理任务记录", jobs.Purge)
	scheduler.Every(time.Hour, "清理会话与验证码", accounts.PurgeExpired)
	scheduler.Every(time.Hour, "清理邮件发送日志", mailer.Purge)
	scheduler.Every(time.Hour, "清理批量操作记录", batches.Purge)
	scheduler.Every(time.Hour, "清理支付异常记录", payments.PurgeIssues)
	scheduler.Every(time.Hour, "发送到期与流量提醒", func(ctx context.Context) error { return mailer.Remind(ctx, time.Now()) })
	scheduler.Every(time.Minute, "自动备份", func(context.Context) error { return backups.RunDue(time.Now()) })

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	if err := r.SetTrustedProxies(trustedProxies); err != nil {
		return nil, err
	}
	r.RedirectTrailingSlash = false
	r.Use(recovery, securityHeaders)
	r.NoRoute(httpx.Handler(func(*gin.Context) (any, error) { return nil, httpx.ErrNotFound }).Gin)
	r.Match([]string{http.MethodGet, http.MethodHead}, "/healthz", httpx.Handler(func(c *gin.Context) (any, error) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), healthTimeout)
		defer cancel()
		if err := s.DB.PingContext(ctx); err != nil {
			slog.Error("健康检查失败", "err", err)
			return nil, httpx.ErrBusy
		}
		return "ok", nil
	}).Gin)

	(&user.Handler{
		Accounts: accounts, Orders: orders, Payments: payments, Settings: settings, Stats: stats, Plans: subscriptions, Tracker: tracker,
		Notices: notices, Knowledge: knowledge, Tickets: tickets, GiftCards: giftCards, Invites: invites, Commissions: commissions, Withdrawals: withdrawals,
		TelegramBot: bot, Telegram: telegram,
	}).Register(r.Group("/api/v1/user"))
	system := service.NewSystem(s, jobs, scheduler, mailer, backups, trafficQueue)
	(&admin.Handler{
		Accounts: accounts, Users: users, Batches: batches, Resets: resets, Catalog: catalog, Orders: orders, Settings: settings, Stats: stats, Jobs: jobs, Logs: logs,
		Payments: payments, Mailer: mailer, Notices: notices, Knowledge: knowledge, Tickets: tickets, Coupons: coupons, GiftCards: giftCards, Store: s, Tracker: tracker, SubscribeTemplates: templates,
		Routes: routes, Loads: loads,
		Backups: backups, System: system,
		Commissions: commissions, Withdrawals: withdrawals, TelegramBot: bot,
	}).Register(r.Group("/api/v1/admin"))
	(&client.Handler{Subscriptions: subscriptions, Settings: settings}).Register(r)
	soga.NewHandler(nodes, loads, tracker).Register(r)
	return &App{
		Handler: r, Accounts: accounts, Settings: settings, Resets: resets, Catalog: catalog, Orders: orders, Jobs: jobs, Scheduler: scheduler,
		Payments: payments, Mailer: mailer, Captcha: captcha, Tickets: tickets, Loads: loads, Commissions: commissions, TelegramBot: bot, Backups: backups,
		System: system, Nodes: nodes, TrafficQueue: trafficQueue,
	}, nil
}

// recovery 不使用 gin 自带的实现，因为它会把请求头写进日志，其中有节点密钥。
func recovery(c *gin.Context) {
	defer func() {
		if v := recover(); v != nil {
			if v == http.ErrAbortHandler {
				panic(v)
			}
			slog.ErrorContext(c.Request.Context(), "请求处理崩溃", "route", c.FullPath(), "panic", v, "stack", string(debug.Stack()))
			httpx.Abort(c, httpx.ErrInternal)
		}
	}()
	c.Next()
}

func securityHeaders(c *gin.Context) {
	h := c.Writer.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
}
