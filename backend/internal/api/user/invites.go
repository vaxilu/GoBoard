package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type inviteCode struct {
	Code      string    `json:"code"`
	Visits    int64     `json:"visits"`
	CreatedAt time.Time `json:"created_at"`
	// Used 表示一次性邀请码已被使用
	Used bool `json:"used"`
}

type inviteOverview struct {
	Codes             []inviteCode `json:"codes"`
	CodeLimit         int32        `json:"code_limit"`
	CodeReusable      bool         `json:"code_reusable"`
	InviteeCount      int64        `json:"invitee_count"`
	CommissionBalance int64        `json:"commission_balance"`
	Earned            int64        `json:"earned"`
	Pending           int64        `json:"pending"`
	// CommissionRate 是佣金占在线支付金额的百分比，开启分销时再按各级比例分配
	CommissionRate int32 `json:"commission_rate"`
	FirstOrderOnly bool  `json:"first_order_only"`
	// HoldDays 是订单完成后到账的天数，AutoConfirm 为假时改为审核后到账
	HoldDays    int  `json:"hold_days"`
	AutoConfirm bool `json:"auto_confirm"`
	// WithdrawalPending 表示有待审核的提现，此时不能再申请
	WithdrawalPending bool `json:"withdrawal_pending"`
}

func (h *Handler) inviteOverview(c *gin.Context) (any, error) {
	user := session.Current(c)
	o, err := h.Invites.Overview(c.Request.Context(), user)
	if err != nil {
		return nil, err
	}
	out := inviteOverview{
		Codes: make([]inviteCode, len(o.Codes)), CodeLimit: o.CodeLimit, InviteeCount: o.Invitees,
		CommissionBalance: user.CommissionBalance, Earned: o.Earned, Pending: o.Pending,
		CodeReusable: o.Reusable, CommissionRate: o.Percent, FirstOrderOnly: o.FirstOnly,
		HoldDays: o.HoldDays, AutoConfirm: o.AutoConfirm, WithdrawalPending: o.Withdrawing,
	}
	for i, code := range o.Codes {
		out.Codes[i] = inviteCode{code.Code, code.Visits, code.CreatedAt, code.UsedAt != nil}
	}
	return out, nil
}

func (h *Handler) createInviteCode(c *gin.Context) (any, error) {
	return nil, h.Invites.Generate(c.Request.Context(), session.Current(c).ID)
}

func (h *Handler) visitInvite(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Code string `json:"code"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Invites.Visit(c.Request.Context(), in.Code, c.ClientIP())
}

type commission struct {
	ID    int64 `json:"id"`
	Level int8  `json:"level"`
	// Email 是下单用户的邮箱，只保留首字母和域名
	Email   string `json:"email"`
	OrderNo string `json:"order_no"`
	// OrderAmount 是计算佣金的在线支付金额
	OrderAmount int64     `json:"order_amount"`
	Amount      int64     `json:"amount"`
	CreatedAt   time.Time `json:"created_at"`
}

func (h *Handler) listCommissions(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Commissions.Logs(c.Request.Context(), session.Current(c).ID, page)
	if err != nil {
		return nil, err
	}
	items := make([]commission, len(rows))
	for i, r := range rows {
		items[i] = commission{r.ID, r.Level, service.MaskEmails(r.BuyerEmail), r.OrderNo, r.OrderAmount, r.Amount, r.CreatedAt}
	}
	return httpx.List[commission]{Items: items, Total: total}, nil
}

func (h *Handler) transferCommission(c *gin.Context) (any, error) {
	in, err := httpx.Bind[struct {
		Amount int64 `json:"amount"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Commissions.Transfer(c.Request.Context(), session.Current(c).ID, in.Amount)
}

type withdrawal struct {
	ID         int64      `json:"id"`
	Amount     int64      `json:"amount"`
	Method     string     `json:"method"`
	Account    string     `json:"account"`
	Status     string     `json:"status"`
	Note       string     `json:"note"`
	TicketID   int64      `json:"ticket_id"`
	CreatedAt  time.Time  `json:"created_at"`
	ReviewedAt *time.Time `json:"reviewed_at"`
}

func (h *Handler) listWithdrawals(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Withdrawals.Own(c.Request.Context(), session.Current(c).ID, page)
	if err != nil {
		return nil, err
	}
	items := make([]withdrawal, len(rows))
	for i, r := range rows {
		items[i] = withdrawal{r.ID, r.Amount, r.Method, r.Account, r.Status, r.Note, r.TicketID, r.CreatedAt, r.ReviewedAt}
	}
	return httpx.List[withdrawal]{Items: items, Total: total}, nil
}

func (h *Handler) requestWithdrawal(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.WithdrawalInput](c)
	if err != nil {
		return nil, err
	}
	ticketID, err := h.Withdrawals.Request(c.Request.Context(), session.ActorOf(c), httpx.RequestLanguage(c), in)
	if err != nil {
		return nil, err
	}
	return gin.H{"ticket_id": ticketID}, nil
}
