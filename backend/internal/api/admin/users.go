package admin

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type user struct {
	ID                int64              `json:"id"`
	Version           int32              `json:"version"`
	Email             string             `json:"email"`
	PlanID            *int64             `json:"plan_id"`
	PlanName          *string            `json:"plan_name"`
	GroupName         *string            `json:"group_name"`
	Upload            int64              `json:"upload"`
	Download          int64              `json:"download"`
	TrafficLimit      int64              `json:"traffic_limit"`
	ExpiredAt         *time.Time         `json:"expired_at"`
	NextResetAt       *time.Time         `json:"next_reset_at"`
	SpeedLimit        *int32             `json:"speed_limit"`
	DeviceLimit       *int32             `json:"device_limit"`
	Balance           int64              `json:"balance"`
	CommissionBalance int64              `json:"commission_balance"`
	Banned            bool               `json:"banned"`
	IsAdmin           bool               `json:"is_admin"`
	Status            service.UserStatus `json:"status"`
	OnlineDevices     int                `json:"online_devices"`
	Remarks           string             `json:"remarks"`
	LastLoginAt       *time.Time         `json:"last_login_at"`
	LastOnlineAt      *time.Time         `json:"last_online_at"`
	CreatedAt         time.Time          `json:"created_at"`
}

func (h *Handler) newUser(row *db.UsersWithPlanRow) user {
	u := &row.User
	out := user{
		ID: u.ID, Version: u.Version, Email: u.Email, PlanID: u.PlanID, Upload: u.Upload, Download: u.Download, TrafficLimit: u.TrafficLimit,
		ExpiredAt: u.ExpiredAt, NextResetAt: u.NextResetAt, SpeedLimit: u.SpeedLimit, DeviceLimit: u.DeviceLimit,
		Balance: u.Balance, CommissionBalance: u.CommissionBalance, Banned: u.Banned, IsAdmin: u.IsAdmin,
		Status: service.StatusOf(u, time.Now()), OnlineDevices: h.Tracker.Devices(u.ID), Remarks: u.Remarks,
		LastLoginAt: u.LastLoginAt, LastOnlineAt: u.LastOnlineAt, CreatedAt: u.CreatedAt,
	}
	if u.PlanID != nil {
		out.PlanName, out.GroupName = &row.PlanName, &row.GroupName
	}
	return out
}

type userDetail struct {
	user
	UUID           string                 `json:"uuid"`
	Discount       *int32                 `json:"discount"`
	CommissionMode service.CommissionMode `json:"commission_mode"`
	CommissionRate *int32                 `json:"commission_rate"`
	InviterID      *int64                 `json:"inviter_id"`
	InviterEmail   string                 `json:"inviter_email"`
	InviteeCount   int64                  `json:"invitee_count"`
	TelegramID     *int64                 `json:"telegram_id"`
	RemindExpire   bool                   `json:"remind_expire"`
	RemindTraffic  bool                   `json:"remind_traffic"`
	LastResetAt    *time.Time             `json:"last_reset_at"`
	ResetCount     int32                  `json:"reset_count"`
	SubscribeURL   string                 `json:"subscribe_url"`
}

func (h *Handler) userByID(c *gin.Context, id int64) (any, error) {
	d, err := h.Users.Get(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	u := &d.User
	return userDetail{
		user: h.newUser(&d.UsersWithPlanRow), UUID: u.Uuid, Discount: u.Discount, CommissionMode: service.CommissionMode(u.CommissionMode),
		CommissionRate: u.CommissionRate, InviterID: u.InviterID, InviterEmail: d.InviterEmail, InviteeCount: d.InviteeCount,
		TelegramID: u.TelegramID, RemindExpire: u.RemindExpire, RemindTraffic: u.RemindTraffic, LastResetAt: u.LastResetAt,
		ResetCount: u.ResetCount, SubscribeURL: h.Settings.Get().SubscribeURL(u.SubscribeToken),
	}, nil
}

// userFilter 是接口中的筛选条件，与 service.UserFilter 的字段一一对应。
type userFilter struct {
	Query      string                  `json:"q"`
	PlanID     *int64                  `json:"plan_id"`
	Status     service.UserStatus      `json:"status"`
	Match      service.ConditionMatch  `json:"match"`
	Conditions []service.UserCondition `json:"conditions"`
}

// userScope 是批量操作、群发和导出的范围。
type userScope struct {
	Scope   service.ScopeKind `json:"scope"`
	Filter  userFilter        `json:"filter"`
	UserIDs []int64           `json:"user_ids"`
}

func (s userScope) scope() service.UserScope {
	return service.UserScope{Scope: s.Scope, Filter: service.UserFilter(s.Filter), UserIDs: s.UserIDs}
}

func (h *Handler) listUsers(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter := service.UserFilter{Query: c.Query("q"), Status: service.UserStatus(c.Query("status")), Match: service.ConditionMatch(c.Query("match"))}
	if s := c.Query("plan_id"); s != "" {
		id, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, httpx.Invalid("套餐不正确")
		}
		filter.PlanID = &id
	}
	if s := c.Query("conditions"); s != "" {
		if err := json.Unmarshal([]byte(s), &filter.Conditions); err != nil {
			return nil, httpx.Invalid("筛选条件不正确")
		}
	}
	rows, total, err := h.Users.List(c.Request.Context(), filter, c.Query("sort"), page)
	if err != nil {
		return nil, err
	}
	items := make([]user, len(rows))
	for i := range rows {
		items[i] = h.newUser(&rows[i])
	}
	return httpx.List[user]{Items: items, Total: total}, nil
}

func (h *Handler) getUser(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return h.userByID(c, id)
}

func (h *Handler) createUser(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.CreateUserInput](c)
	if err != nil {
		return nil, err
	}
	id, err := h.Accounts.Create(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return h.userByID(c, id)
}

func (h *Handler) generateUsers(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.GenerateInput](c)
	if err != nil {
		return nil, err
	}
	httpx.AllowSlow(c, service.GenerateTimeout+10*time.Second)
	users, err := h.Accounts.Generate(c.Request.Context(), session.ActorOf(c), in)
	if err != nil {
		return nil, err
	}
	return httpx.File{Name: "users.csv", Write: users.WriteCSV}, nil
}

func (h *Handler) updateUser(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.UpdateUserInput](c)
	if err != nil {
		return nil, err
	}
	if err := h.Accounts.Update(c.Request.Context(), session.ActorOf(c), id, in); err != nil {
		return nil, err
	}
	return h.userByID(c, id)
}

func (h *Handler) deleteUser(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.Delete(c.Request.Context(), session.ActorOf(c), id)
}

func (h *Handler) setUserPassword(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		Password string `json:"password"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.SetPassword(c.Request.Context(), session.ActorOf(c), id, in.Password)
}

// resetUserTraffic 的请求体可以省略。
func (h *Handler) resetUserTraffic(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	var in struct {
		Note string `json:"note"`
	}
	if c.Request.ContentLength != 0 {
		if in, err = httpx.Bind[struct {
			Note string `json:"note"`
		}](c); err != nil {
			return nil, err
		}
	}
	return nil, h.Accounts.ResetTraffic(c.Request.Context(), session.Current(c).ID, id, in.Note)
}

func (h *Handler) resetUserSubscription(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	_, err = h.Accounts.ResetSubscription(c.Request.Context(), session.ActorOf(c), id, false)
	return nil, err
}

func (h *Handler) unbindUserTelegram(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.UnbindTelegram(c.Request.Context(), id)
}

func (h *Handler) adjustUserBalance(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.AdjustBalanceInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.AdjustBalance(c.Request.Context(), session.ActorOf(c), id, in)
}

type balanceLog struct {
	ID            int64     `json:"id"`
	Account       string    `json:"account"`
	Kind          string    `json:"kind"`
	Amount        int64     `json:"amount"`
	BalanceAfter  int64     `json:"balance_after"`
	Ref           string    `json:"ref"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
	OperatorEmail string    `json:"operator_email"`
}

func (h *Handler) listBalanceLogs(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Accounts.BalanceLogs(c.Request.Context(), id, page)
	items := make([]balanceLog, len(rows))
	for i, r := range rows {
		items[i] = balanceLog(r)
	}
	return httpx.List[balanceLog]{Items: items, Total: total}, err
}

type rateUsage struct {
	RatePercent int32 `json:"rate_percent"`
	Upload      int64 `json:"upload"`
	Download    int64 `json:"download"`
	Charged     int64 `json:"charged"`
}

// userTraffic 是一天的流量，Rates 按计费倍率拆分。
type userTraffic struct {
	traffic
	Charged int64       `json:"charged"`
	Rates   []rateUsage `json:"rates"`
}

func (h *Handler) userTraffic(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	days, err := queryDays(c, 90)
	if err != nil {
		return nil, err
	}
	rows, err := h.Stats.User(c.Request.Context(), id, days)
	out := []userTraffic{}
	for _, r := range rows {
		// 同一天按倍率分为多行，且彼此相邻
		date := r.Date.Format(time.DateOnly)
		if len(out) == 0 || out[len(out)-1].Date != date {
			out = append(out, userTraffic{traffic: traffic{Date: date}})
		}
		day := &out[len(out)-1]
		day.Upload += r.Upload
		day.Download += r.Download
		day.Charged += r.Charged
		day.Rates = append(day.Rates, rateUsage{r.RatePercent, r.Upload, r.Download, r.Charged})
	}
	return out, err
}

// queryDays 读取天数参数，默认 30。
func queryDays(c *gin.Context, limit int) (int, error) {
	days, err := strconv.Atoi(c.DefaultQuery("days", "30"))
	if err != nil || days < 1 || days > limit {
		return 0, httpx.Invalidf("天数应在 1 到 %d 之间", limit)
	}
	return days, nil
}

type userSession struct {
	ID         int64     `json:"id"`
	Audience   string    `json:"audience"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
}

func (h *Handler) listUserSessions(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	rows, err := h.Accounts.UserSessions(c.Request.Context(), id)
	out := make([]userSession, len(rows))
	for i, r := range rows {
		out[i] = userSession{r.ID, r.Audience, r.UserAgent, r.Ip, r.CreatedAt, r.LastSeenAt}
	}
	return out, err
}

func (h *Handler) revokeUserSession(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	sessionID, err := strconv.ParseInt(c.Param("session"), 10, 64)
	if err != nil {
		return nil, httpx.ErrNotFound
	}
	return nil, h.Accounts.RevokeUserSession(c.Request.Context(), id, sessionID)
}

func (h *Handler) revokeUserSessions(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Accounts.RevokeUserSessions(c.Request.Context(), id)
}

func (h *Handler) startUserBatch(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		RequestID service.RequestID  `json:"request_id"`
		Action    service.UserAction `json:"action"`
		userScope
		service.UserActionParams
		Expected int64 `json:"expected"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.Batches.Start(c.Request.Context(), session.Current(c), service.NewUserBatch{
		RequestID: req.RequestID, Action: req.Action, UserScope: req.scope(), UserActionParams: req.UserActionParams, Expected: req.Expected,
	})
	return gin.H{"total": n}, err
}

// summarizeUsers 只读取数据，因范围可能很大而用请求体提交。
func (h *Handler) summarizeUsers(c *gin.Context) (any, error) {
	req, err := httpx.Bind[userScope](c)
	if err != nil {
		return nil, err
	}
	s, err := h.Users.Summary(c.Request.Context(), req.scope())
	return gin.H{"total": s.Total, "recipients": s.Recipients, "no_expiry": s.NoExpiry}, err
}

type userBatch struct {
	ID            int64           `json:"id"`
	Action        string          `json:"action"`
	Params        json.RawMessage `json:"params"`
	Status        string          `json:"status"`
	Total         int32           `json:"total"`
	Processed     int32           `json:"processed"`
	Changed       int32           `json:"changed"`
	CreatedAt     time.Time       `json:"created_at"`
	OperatorEmail string          `json:"operator_email"`
}

func (h *Handler) listUserBatches(c *gin.Context) (any, error) {
	rows, err := h.Batches.List(c.Request.Context())
	out := make([]userBatch, len(rows))
	for i, r := range rows {
		out[i] = userBatch{r.ID, r.Action, r.Params, r.Status, r.Total, r.Processed, r.Changed, r.CreatedAt, r.OperatorEmail}
	}
	return out, err
}

func (h *Handler) stopUserBatch(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Batches.Stop(c.Request.Context(), id)
}

func (h *Handler) resumeUserBatch(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Batches.Resume(c.Request.Context(), id)
}

func (h *Handler) exportUsers(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		userScope
		WithSubscribeURL bool `json:"with_subscribe_url"`
	}](c)
	if err != nil {
		return nil, err
	}
	write, err := h.Users.Export(c.Request.Context(), req.scope(), h.Settings.Get(), req.WithSubscribeURL)
	if err != nil {
		return nil, err
	}
	httpx.AllowSlow(c, exportTimeout)
	return httpx.File{Name: "users.csv", Write: write}, nil
}

// exportTimeout 是导出文件的时限。
const exportTimeout = 10 * time.Minute

type resetLogItem struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	Email         string    `json:"email"`
	Upload        int64     `json:"upload"`
	Download      int64     `json:"download"`
	Source        string    `json:"source"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"created_at"`
	OperatorEmail string    `json:"operator_email"`
}

// queryUserID 读取筛选条件 user_id，没有填写时返回 nil。
func queryUserID(c *gin.Context) (*int64, error) {
	s := c.Query("user_id")
	if s == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil, httpx.Invalid("用户不正确")
	}
	return &id, nil
}

func resetLogFilter(c *gin.Context) (f service.ResetLogFilter, err error) {
	f = service.ResetLogFilter{Email: c.Query("q"), Source: service.ResetSource(c.Query("source"))}
	if f.UserID, err = queryUserID(c); err != nil {
		return f, err
	}
	if f.From, err = queryTime(c, "from"); err != nil {
		return f, err
	}
	f.To, err = queryTime(c, "to")
	return f, err
}

func (h *Handler) listResetLogs(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	filter, err := resetLogFilter(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Resets.Logs(c.Request.Context(), filter, page)
	items := make([]resetLogItem, len(rows))
	for i, r := range rows {
		items[i] = resetLogItem(r)
	}
	return httpx.List[resetLogItem]{Items: items, Total: total}, err
}

func (h *Handler) resetLogStats(c *gin.Context) (any, error) {
	days, err := queryDays(c, 365)
	if err != nil {
		return nil, err
	}
	return h.Resets.LogStats(c.Request.Context(), days)
}

func (h *Handler) exportResetLogs(c *gin.Context) (any, error) {
	filter, err := resetLogFilter(c)
	if err != nil {
		return nil, err
	}
	write, err := h.Resets.ExportLogs(c.Request.Context(), filter)
	if err != nil {
		return nil, err
	}
	httpx.AllowSlow(c, exportTimeout)
	return httpx.File{Name: "traffic-resets.csv", Write: write}, nil
}
