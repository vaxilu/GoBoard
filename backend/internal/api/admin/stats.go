package admin

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

type usage struct {
	Upload   int64 `json:"upload"`
	Download int64 `json:"download"`
}

type overview struct {
	Today              string             `json:"today"`
	TodayRevenue       service.Comparison `json:"today_revenue"`
	MonthRevenue       service.Comparison `json:"month_revenue"`
	MonthCommission    service.Comparison `json:"month_commission"`
	NewUsers           service.Comparison `json:"new_users"`
	NewUsersDaily      []int64            `json:"new_users_daily"`
	TrafficDaily       []int64            `json:"traffic_daily"`
	WaitingTickets     int64              `json:"waiting_tickets"`
	PendingCommissions int64              `json:"pending_commissions"`
	PendingWithdrawals int64              `json:"pending_withdrawals"`
	UserCount          int64              `json:"user_count"`
	ActiveUserCount    int64              `json:"active_user_count"`
	OnlineUserCount    int                `json:"online_user_count"`
	OnlineDeviceCount  int                `json:"online_device_count"`
	ServerCount        int                `json:"server_count"`
	OnlineServerCount  int                `json:"online_server_count"`
	TodayTraffic       usage              `json:"today_traffic"`
	MonthTraffic       usage              `json:"month_traffic"`
	TotalTraffic       usage              `json:"total_traffic"`
}

func (h *Handler) overview(c *gin.Context) (any, error) {
	o, err := h.Stats.Overview(c.Request.Context())
	if err != nil {
		return nil, err
	}
	return overview{
		Today: o.Today.Format(time.DateOnly), TodayRevenue: o.TodayRevenue, MonthRevenue: o.MonthRevenue, MonthCommission: o.MonthCommission, NewUsers: o.NewUsers,
		NewUsersDaily: o.NewUsersDaily[:], TrafficDaily: o.TrafficDaily[:],
		WaitingTickets: o.WaitingTickets, PendingCommissions: o.PendingCommissions, PendingWithdrawals: o.PendingWithdrawals,
		UserCount: o.Users.Total, ActiveUserCount: o.Users.Active, OnlineUserCount: o.OnlineUsers, OnlineDeviceCount: o.OnlineDevices,
		ServerCount: o.Servers, OnlineServerCount: o.OnlineServers,
		TodayTraffic: usage{o.TodayTraffic.Upload, o.TodayTraffic.Download}, MonthTraffic: usage{o.MonthTraffic.Upload, o.MonthTraffic.Download},
		TotalTraffic: usage(o.TotalTraffic),
	}, nil
}

// dayRange 读取统计范围：days 为最近几天，或 from、to 两个日期，都包含在内。
func (h *Handler) dayRange(c *gin.Context) (service.DayRange, error) {
	q := service.DayQuery{From: c.Query("from"), To: c.Query("to")}
	if days, ok := c.GetQuery("days"); ok {
		var err error
		if q.Days, err = strconv.Atoi(days); err != nil || q.Days < 1 {
			q.Days = -1
		}
	}
	return h.Stats.Range(q)
}

type revenueDay struct {
	Date            string `json:"date"`
	Revenue         int64  `json:"revenue"`
	RevenueCount    int64  `json:"revenue_count"`
	Commission      int64  `json:"commission"`
	CommissionCount int64  `json:"commission_count"`
}

func (h *Handler) revenue(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	days, err := h.Stats.Revenue(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	out := make([]revenueDay, len(days))
	for i, d := range days {
		out[i] = revenueDay{d.Date.Format(time.DateOnly), d.Revenue, d.RevenueCount, d.Commission, d.CommissionCount}
	}
	return out, nil
}

func (h *Handler) exportRevenue(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	write, err := h.Stats.ExportRevenue(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	return httpx.File{Name: "revenue-" + r.From.Format(time.DateOnly) + "_" + r.To.Format(time.DateOnly) + ".csv", Write: write}, nil
}

func (h *Handler) siteTraffic(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	days, err := h.Stats.Traffic(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	out := make([]traffic, len(days))
	for i, d := range days {
		out[i] = traffic{d.Date.Format(time.DateOnly), d.Upload, d.Download}
	}
	return out, nil
}

type trafficRank struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Value    int64  `json:"value"`
	Compared int64  `json:"compared"`
	Previous *int64 `json:"previous"`
}

func trafficRanks(ranks []service.TrafficRank, err error) (any, error) {
	if err != nil {
		return nil, err
	}
	out := make([]trafficRank, len(ranks))
	for i, r := range ranks {
		out[i] = trafficRank(r)
	}
	return out, nil
}

func (h *Handler) topServers(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	return trafficRanks(h.Stats.TopServers(c.Request.Context(), r))
}

func (h *Handler) topTrafficUsers(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	return trafficRanks(h.Stats.TopTrafficUsers(c.Request.Context(), r))
}

type inviterRank struct {
	ID         int64  `json:"id"`
	Email      string `json:"email"`
	Invitees   int64  `json:"invitees"`
	Commission int64  `json:"commission"`
}

func (h *Handler) topInviters(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	rows, err := h.Stats.TopInviters(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	out := make([]inviterRank, len(rows))
	for i, row := range rows {
		out[i] = inviterRank(row)
	}
	return out, nil
}

type payerRank struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Amount int64  `json:"amount"`
	Count  int64  `json:"count"`
}

func (h *Handler) topPayers(c *gin.Context) (any, error) {
	r, err := h.dayRange(c)
	if err != nil {
		return nil, err
	}
	rows, err := h.Stats.TopPayers(c.Request.Context(), r)
	if err != nil {
		return nil, err
	}
	out := make([]payerRank, len(rows))
	for i, row := range rows {
		out[i] = payerRank(row)
	}
	return out, nil
}
