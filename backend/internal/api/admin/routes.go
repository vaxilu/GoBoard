// Package admin 注册管理端接口。
package admin

import (
	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/service"
	"goboard/internal/store"
)

type Handler struct {
	Accounts           *service.Accounts
	Users              *service.Users
	Batches            *service.UserBatches
	Resets             *service.Resets
	Catalog            *service.Catalog
	Orders             *service.Orders
	Payments           *service.Payments
	Settings           *service.SettingsStore
	Stats              *service.Stats
	Jobs               *service.Jobs
	Logs               *service.AdminLogs
	Mailer             *service.Mailer
	Notices            *service.Notices
	Knowledge          *service.Knowledge
	Tickets            *service.Tickets
	Commissions        *service.Commissions
	Withdrawals        *service.Withdrawals
	Coupons            *service.Coupons
	GiftCards          *service.GiftCards
	SubscribeTemplates *service.SubscribeTemplates
	Store              *store.Store
	Tracker            *online.Tracker
	Routes             *service.Routes
	Machines           *service.Machines
	Loads              *service.Loads
	Backups            *service.Backups
	System             *service.System
	TelegramBot        *service.TelegramBot

	basePath string
}

// Register 注册管理端路由。除登录外的接口都挂在 private 上。
func (h *Handler) Register(r *gin.RouterGroup) {
	h.basePath = r.BasePath()
	r.Use(h.requireAdminHost)
	s := &session.Handler{Audience: auth.AudienceAdmin, Accounts: h.Accounts}
	r.POST("/auth/login", httpx.Handler(s.Login).Gin)

	private := r.Group("", s.Require, h.logWrites)
	private.GET("/profile", httpx.Handler(s.Profile).Gin)
	s.Register(private)
	private.GET("/overview", httpx.Handler(h.overview).Gin)
	private.GET("/stats/revenue", httpx.Handler(h.revenue).Gin)
	private.GET("/stats/revenue/export", httpx.Handler(h.exportRevenue).Gin)
	private.GET("/stats/traffic", httpx.Handler(h.siteTraffic).Gin)
	private.GET("/stats/servers", httpx.Handler(h.topServers).Gin)
	private.GET("/stats/users", httpx.Handler(h.topTrafficUsers).Gin)
	private.GET("/stats/inviters", httpx.Handler(h.topInviters).Gin)
	private.GET("/stats/payers", httpx.Handler(h.topPayers).Gin)

	private.GET("/users", httpx.Handler(h.listUsers).Gin)
	private.POST("/users", httpx.Handler(h.createUser).Gin)
	private.POST("/users/generate", httpx.Handler(h.generateUsers).Gin)
	private.POST("/users/export", httpx.Handler(h.exportUsers).Gin)
	private.GET("/users/batches", httpx.Handler(h.listUserBatches).Gin)
	private.POST("/users/batches", httpx.Handler(h.startUserBatch).Gin)
	private.POST("/users/batches/:id/stop", httpx.Handler(h.stopUserBatch).Gin)
	private.POST("/users/batches/:id/resume", httpx.Handler(h.resumeUserBatch).Gin)
	private.POST("/users/summary", httpx.Handler(h.summarizeUsers).Gin)
	private.GET("/users/:id", httpx.Handler(h.getUser).Gin)
	private.PUT("/users/:id", httpx.Handler(h.updateUser).Gin)
	private.DELETE("/users/:id", httpx.Handler(h.deleteUser).Gin)
	private.PUT("/users/:id/password", httpx.Handler(h.setUserPassword).Gin)
	private.POST("/users/:id/reset-traffic", httpx.Handler(h.resetUserTraffic).Gin)
	private.POST("/users/:id/reset-subscription", httpx.Handler(h.resetUserSubscription).Gin)
	private.POST("/users/:id/balance", httpx.Handler(h.adjustUserBalance).Gin)
	private.GET("/users/:id/balance-logs", httpx.Handler(h.listBalanceLogs).Gin)
	private.GET("/users/:id/commissions", httpx.Handler(h.listUserCommissions).Gin)
	private.GET("/users/:id/traffic", httpx.Handler(h.userTraffic).Gin)
	private.GET("/users/:id/sessions", httpx.Handler(h.listUserSessions).Gin)
	private.DELETE("/users/:id/sessions", httpx.Handler(h.revokeUserSessions).Gin)
	private.DELETE("/users/:id/sessions/:session", httpx.Handler(h.revokeUserSession).Gin)
	private.DELETE("/users/:id/telegram", httpx.Handler(h.unbindUserTelegram).Gin)
	private.GET("/traffic-resets", httpx.Handler(h.listResetLogs).Gin)
	private.GET("/traffic-resets/stats", httpx.Handler(h.resetLogStats).Gin)
	private.GET("/traffic-resets/export", httpx.Handler(h.exportResetLogs).Gin)

	private.GET("/plans", httpx.Handler(h.listPlans).Gin)
	private.POST("/plans", httpx.Handler(h.createPlan).Gin)
	private.POST("/plans/sort", httpx.Handler(h.sortPlans).Gin)
	private.PUT("/plans/:id", httpx.Handler(h.updatePlan).Gin)
	private.PUT("/plans/:id/switches", httpx.Handler(h.setPlanSwitches).Gin)
	private.DELETE("/plans/:id", httpx.Handler(h.deletePlan).Gin)
	private.GET("/groups", httpx.Handler(h.listGroups).Gin)
	private.POST("/groups", httpx.Handler(h.createGroup).Gin)
	private.PUT("/groups/:id", httpx.Handler(h.updateGroup).Gin)
	private.DELETE("/groups/:id", httpx.Handler(h.deleteGroup).Gin)

	private.GET("/orders", httpx.Handler(h.listOrders).Gin)
	private.POST("/orders", httpx.Handler(h.assignOrder).Gin)
	private.GET("/orders/:id", httpx.Handler(h.getOrder).Gin)
	private.POST("/orders/:id/pay", httpx.Handler(h.payOrder).Gin)
	private.POST("/orders/:id/cancel", httpx.Handler(h.cancelOrder).Gin)
	private.PUT("/orders/:id/commission", httpx.Handler(h.setOrderCommission).Gin)
	private.POST("/orders/:id/sync-payment", httpx.Handler(h.syncOrderPayment).Gin)
	private.GET("/payments", httpx.Handler(h.listPayments).Gin)
	private.POST("/payments", httpx.Handler(h.createPayment).Gin)
	private.POST("/payments/sort", httpx.Handler(h.sortPayments).Gin)
	private.GET("/payments/gateways", httpx.Handler(h.listGateways).Gin)
	private.GET("/payments/issues", httpx.Handler(h.listPaymentIssues).Gin)
	private.PUT("/payments/:id", httpx.Handler(h.updatePayment).Gin)
	private.PUT("/payments/:id/enabled", httpx.Handler(h.setPaymentEnabled).Gin)
	private.DELETE("/payments/:id", httpx.Handler(h.deletePayment).Gin)

	private.GET("/coupons", httpx.Handler(h.listCoupons).Gin)
	private.POST("/coupons", httpx.Handler(h.createCoupon).Gin)
	private.POST("/coupons/generate", httpx.Handler(h.generateCoupons).Gin)
	private.PUT("/coupons/:id", httpx.Handler(h.updateCoupon).Gin)
	private.PUT("/coupons/:id/enabled", httpx.Handler(h.setCouponEnabled).Gin)
	private.DELETE("/coupons/:id", httpx.Handler(h.deleteCoupon).Gin)
	private.GET("/gift-cards/templates", httpx.Handler(h.listGiftTemplates).Gin)
	private.GET("/gift-cards/templates/options", httpx.Handler(h.listGiftTemplateOptions).Gin)
	private.POST("/gift-cards/templates", httpx.Handler(h.createGiftTemplate).Gin)
	private.PUT("/gift-cards/templates/:id", httpx.Handler(h.updateGiftTemplate).Gin)
	private.PUT("/gift-cards/templates/:id/enabled", httpx.Handler(h.setGiftTemplateEnabled).Gin)
	private.DELETE("/gift-cards/templates/:id", httpx.Handler(h.deleteGiftTemplate).Gin)
	private.GET("/gift-cards/codes", httpx.Handler(h.listGiftCodes).Gin)
	private.POST("/gift-cards/codes", httpx.Handler(h.generateGiftCodes).Gin)
	private.GET("/gift-cards/codes/export", httpx.Handler(h.exportGiftCodes).Gin)
	private.PUT("/gift-cards/codes/:id", httpx.Handler(h.updateGiftCode).Gin)
	private.PUT("/gift-cards/codes/:id/enabled", httpx.Handler(h.setGiftCodeEnabled).Gin)
	private.DELETE("/gift-cards/codes/:id", httpx.Handler(h.deleteGiftCode).Gin)
	private.GET("/gift-cards/usages", httpx.Handler(h.listGiftUsages).Gin)
	private.GET("/gift-cards/stats", httpx.Handler(h.giftStats).Gin)

	private.GET("/servers", httpx.Handler(h.listServers).Gin)
	private.POST("/servers", httpx.Handler(h.createServer).Gin)
	private.GET("/servers/keys", httpx.Handler(h.generateKeys).Gin)
	private.POST("/servers/sort", httpx.Handler(h.sortServers).Gin)
	private.POST("/servers/batch-update", httpx.Handler(h.batchUpdateServers).Gin)
	private.POST("/servers/batch-delete", httpx.Handler(h.batchDeleteServers).Gin)
	private.POST("/servers/batch-reset-traffic", httpx.Handler(h.batchResetServerTraffic).Gin)
	private.GET("/servers/:id", httpx.Handler(h.getServer).Gin)
	private.PUT("/servers/:id", httpx.Handler(h.updateServer).Gin)
	private.DELETE("/servers/:id", httpx.Handler(h.deleteServer).Gin)
	private.POST("/servers/:id/copy", httpx.Handler(h.copyServer).Gin)
	private.POST("/servers/:id/reset-key", httpx.Handler(h.resetServerKey).Gin)
	private.POST("/servers/:id/reset-config-token", httpx.Handler(h.resetServerConfigToken).Gin)
	private.GET("/servers/:id/loads", httpx.Handler(h.serverLoads).Gin)

	private.GET("/machines", httpx.Handler(h.listMachines).Gin)
	private.POST("/machines", httpx.Handler(h.createMachine).Gin)
	private.GET("/machines/:id", httpx.Handler(h.getMachine).Gin)
	private.PUT("/machines/:id", httpx.Handler(h.updateMachine).Gin)
	private.DELETE("/machines/:id", httpx.Handler(h.deleteMachine).Gin)
	private.POST("/machines/:id/reset-token", httpx.Handler(h.resetMachineToken).Gin)
	private.POST("/machines/:id/reset-config-token", httpx.Handler(h.resetMachineConfigToken).Gin)
	private.GET("/machines/:id/loads", httpx.Handler(h.machineLoads).Gin)

	private.GET("/route-rules", httpx.Handler(h.listRouteRules).Gin)
	private.POST("/route-rules", httpx.Handler(h.createRouteRule).Gin)
	private.POST("/route-rules/sort", httpx.Handler(h.sortRouteRules).Gin)
	private.PUT("/route-rules/:id", httpx.Handler(h.updateRouteRule).Gin)
	private.DELETE("/route-rules/:id", httpx.Handler(h.deleteRouteRule).Gin)
	private.GET("/outbounds", httpx.Handler(h.listOutbounds).Gin)
	private.POST("/outbounds", httpx.Handler(h.createOutbound).Gin)
	private.PUT("/outbounds/:id", httpx.Handler(h.updateOutbound).Gin)
	private.DELETE("/outbounds/:id", httpx.Handler(h.deleteOutbound).Gin)
	private.GET("/audit-logs", httpx.Handler(h.listAuditLogs).Gin)

	private.GET("/notices", httpx.Handler(h.listNotices).Gin)
	private.POST("/notices", httpx.Handler(h.createNotice).Gin)
	private.POST("/notices/sort", httpx.Handler(h.sortNotices).Gin)
	private.GET("/notices/:id", httpx.Handler(h.getNotice).Gin)
	private.PUT("/notices/:id", httpx.Handler(h.updateNotice).Gin)
	private.PUT("/notices/:id/visible", httpx.Handler(h.setNoticeVisible).Gin)
	private.DELETE("/notices/:id", httpx.Handler(h.deleteNotice).Gin)
	private.GET("/knowledge", httpx.Handler(h.listKnowledge).Gin)
	private.POST("/knowledge", httpx.Handler(h.createKnowledge).Gin)
	private.POST("/knowledge/sort", httpx.Handler(h.sortKnowledge).Gin)
	private.GET("/knowledge/:id", httpx.Handler(h.getKnowledge).Gin)
	private.PUT("/knowledge/:id", httpx.Handler(h.updateKnowledge).Gin)
	private.PUT("/knowledge/:id/visible", httpx.Handler(h.setKnowledgeVisible).Gin)
	private.DELETE("/knowledge/:id", httpx.Handler(h.deleteKnowledge).Gin)

	private.GET("/tickets", httpx.Handler(h.listTickets).Gin)
	private.GET("/tickets/waiting", httpx.Handler(h.countWaitingTickets).Gin)
	private.GET("/tickets/:id", httpx.Handler(h.getTicket).Gin)
	private.POST("/tickets/:id/reply", httpx.Handler(h.replyTicket).Gin)
	private.POST("/tickets/:id/close", httpx.Handler(h.closeTicket).Gin)

	private.GET("/withdrawals", httpx.Handler(h.listWithdrawals).Gin)
	private.POST("/withdrawals/:id/approve", httpx.Handler(h.approveWithdrawal).Gin)
	private.POST("/withdrawals/:id/reject", httpx.Handler(h.rejectWithdrawal).Gin)

	private.GET("/settings", httpx.Handler(h.getSettings).Gin)
	private.PUT("/settings/:group", httpx.Handler(h.updateSettings).Gin)
	private.GET("/telegram", httpx.Handler(h.getTelegram).Gin)
	private.POST("/telegram/webhook", httpx.Handler(h.registerTelegram).Gin)

	private.GET("/subscribe-templates", httpx.Handler(h.listSubscribeTemplates).Gin)
	private.GET("/subscribe-templates/:name", httpx.Handler(h.getSubscribeTemplate).Gin)
	private.PUT("/subscribe-templates/:name", httpx.Handler(h.saveSubscribeTemplate).Gin)
	private.DELETE("/subscribe-templates/:name", httpx.Handler(h.resetSubscribeTemplate).Gin)
	private.POST("/subscribe-templates/:name/preview", httpx.Handler(h.previewSubscribeTemplate).Gin)

	private.GET("/jobs", httpx.Handler(h.listJobs).Gin)
	private.POST("/jobs/:id/retry", httpx.Handler(h.retryJob).Gin)
	private.DELETE("/jobs/:id", httpx.Handler(h.deleteJob).Gin)
	private.GET("/system", httpx.Handler(h.systemStatus).Gin)
	private.GET("/backups", httpx.Handler(h.listBackups).Gin)
	private.POST("/backups", httpx.Handler(h.startBackup).Gin)
	private.DELETE("/backups/:name", httpx.Handler(h.deleteBackup).Gin)
	private.GET("/admin-logs", httpx.Handler(h.listAdminLogs).Gin)

	private.GET("/mail/templates", httpx.Handler(h.listMailTemplates).Gin)
	private.GET("/mail/templates/:name", httpx.Handler(h.getMailTemplate).Gin)
	private.PUT("/mail/templates/:name", httpx.Handler(h.saveMailTemplate).Gin)
	private.DELETE("/mail/templates/:name", httpx.Handler(h.resetMailTemplate).Gin)
	private.POST("/mail/templates/:name/preview", httpx.Handler(h.previewMailTemplate).Gin)
	private.POST("/mail/templates/:name/test", httpx.Handler(h.testMailTemplate).Gin)
	private.GET("/mail/logs", httpx.Handler(h.listMailLogs).Gin)
	private.POST("/mail/broadcast", httpx.Handler(h.broadcastMail).Gin)
	private.GET("/mail/broadcasts", httpx.Handler(h.listBroadcasts).Gin)
	private.POST("/mail/broadcasts/:id/stop", httpx.Handler(h.stopBroadcast).Gin)
}
