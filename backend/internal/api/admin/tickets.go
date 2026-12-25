package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
	"goboard/internal/store/db"
)

type ticket struct {
	ID            int64     `json:"id"`
	UserID        int64     `json:"user_id"`
	Email         string    `json:"email"`
	Subject       string    `json:"subject"`
	Level         string    `json:"level"`
	Status        string    `json:"status"`
	ReplyStatus   string    `json:"reply_status"`
	CreatedAt     time.Time `json:"created_at"`
	LastMessageAt time.Time `json:"last_message_at"`
	// WaitingSince 是用户开始等待客服回复的时间，没有在等待时为 nil
	WaitingSince *time.Time `json:"waiting_since"`
}

func newTicket(t db.Ticket, email string) ticket {
	return ticket{t.ID, t.UserID, email, t.Subject, t.Level, t.Status, t.ReplyStatus, t.CreatedAt, t.LastMessageAt, t.WaitingSince}
}

type ticketMessage struct {
	ID        int64     `json:"id"`
	FromAdmin bool      `json:"from_admin"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type ticketDetail struct {
	ticket
	User     user            `json:"user"`
	Messages []ticketMessage `json:"messages"`
}

func (h *Handler) listTickets(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	userID, err := queryUserID(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Tickets.List(c.Request.Context(), service.TicketFilter{
		Query: c.Query("q"), Status: service.TicketStatus(c.Query("status")),
		ReplyStatus: service.TicketReplyStatus(c.Query("reply_status")), Level: service.TicketLevel(c.Query("level")), UserID: userID,
	}, c.Query("sort"), page)
	if err != nil {
		return nil, err
	}
	items := make([]ticket, len(rows))
	for i, r := range rows {
		items[i] = newTicket(r.Ticket, r.Email)
	}
	return httpx.List[ticket]{Items: items, Total: total}, nil
}

func (h *Handler) countWaitingTickets(c *gin.Context) (any, error) {
	count, err := h.Tickets.CountWaiting(c.Request.Context())
	if err != nil {
		return nil, err
	}
	return gin.H{"count": count}, nil
}

func (h *Handler) getTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	after, err := httpx.After(c)
	if err != nil {
		return nil, err
	}
	t, rows, err := h.Tickets.ByID(c.Request.Context(), id, after)
	if err != nil {
		return nil, err
	}
	u, err := h.Users.Get(c.Request.Context(), t.UserID)
	if err != nil {
		return nil, err
	}
	out := ticketDetail{newTicket(t, u.User.Email), h.newUser(&u.UsersWithPlanRow), make([]ticketMessage, len(rows))}
	for i, r := range rows {
		out.Messages[i] = ticketMessage(r)
	}
	return out, nil
}

func (h *Handler) replyTicket(c *gin.Context) (any, error) {
	id, in, err := bindWithID[struct {
		RequestID service.RequestID `json:"request_id"`
		Content   string            `json:"content"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.AnswerNow(c.Request.Context(), session.Current(c).ID, id, in.RequestID, in.Content)
}

func (h *Handler) closeTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.Close(c.Request.Context(), id)
}
