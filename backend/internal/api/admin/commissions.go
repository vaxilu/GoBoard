package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

// orderCommission 是一级上级从订单得到的佣金，用户删除后 UserID 为 null。
type orderCommission struct {
	Level     int8      `json:"level"`
	UserID    *int64    `json:"user_id"`
	Email     *string   `json:"email"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) setOrderCommission(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		Status service.CommissionStatus `json:"status"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Commissions.SetStatus(c.Request.Context(), id, in.Status)
}

type commission struct {
	ID        int64     `json:"id"`
	Level     int8      `json:"level"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
	OrderID   int64     `json:"order_id"`
	OrderNo   string    `json:"order_no"`
	// OrderAmount 是计算佣金的在线支付金额
	OrderAmount int64  `json:"order_amount"`
	BuyerEmail  string `json:"buyer_email"`
}

func (h *Handler) listUserCommissions(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Commissions.Logs(c.Request.Context(), id, page)
	if err != nil {
		return nil, err
	}
	items := make([]commission, len(rows))
	for i, r := range rows {
		items[i] = commission(r)
	}
	return httpx.List[commission]{Items: items, Total: total}, nil
}

type withdrawal struct {
	ID int64 `json:"id"`
	// UserID 在用户删除后为 null
	UserID        *int64     `json:"user_id"`
	Email         string     `json:"email"`
	Amount        int64      `json:"amount"`
	Method        string     `json:"method"`
	Account       string     `json:"account"`
	Status        string     `json:"status"`
	Note          string     `json:"note"`
	TicketID      int64      `json:"ticket_id"`
	OperatorEmail string     `json:"operator_email"`
	CreatedAt     time.Time  `json:"created_at"`
	ReviewedAt    *time.Time `json:"reviewed_at"`
}

func (h *Handler) listWithdrawals(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Withdrawals.List(c.Request.Context(), service.WithdrawalStatus(c.Query("status")), c.Query("q"), page)
	if err != nil {
		return nil, err
	}
	items := make([]withdrawal, len(rows))
	for i, r := range rows {
		w := r.Withdrawal
		items[i] = withdrawal{
			w.ID, w.UserID, r.Email, w.Amount, w.Method, w.Account, w.Status, w.Note, w.TicketID, r.OperatorEmail, w.CreatedAt, w.ReviewedAt,
		}
	}
	return httpx.List[withdrawal]{Items: items, Total: total}, nil
}

func (h *Handler) approveWithdrawal(c *gin.Context) (any, error) {
	return h.reviewWithdrawal(c, service.WithdrawalApproved)
}

func (h *Handler) rejectWithdrawal(c *gin.Context) (any, error) {
	return h.reviewWithdrawal(c, service.WithdrawalRejected)
}

func (h *Handler) reviewWithdrawal(c *gin.Context, status service.WithdrawalStatus) (any, error) {
	id, in, err := bindWithID[struct {
		Note string `json:"note"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Withdrawals.Review(c.Request.Context(), session.ActorOf(c), id, status, in.Note)
}
