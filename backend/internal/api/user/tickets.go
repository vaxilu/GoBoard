package user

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
	Subject       string    `json:"subject"`
	Level         string    `json:"level"`
	Status        string    `json:"status"`
	ReplyStatus   string    `json:"reply_status"`
	Unread        bool      `json:"unread"`
	CreatedAt     time.Time `json:"created_at"`
	LastMessageAt time.Time `json:"last_message_at"`
}

func newTicket(t db.Ticket) ticket {
	return ticket{t.ID, t.Subject, t.Level, t.Status, t.ReplyStatus, t.Unread, t.CreatedAt, t.LastMessageAt}
}

type ticketMessage struct {
	ID        int64     `json:"id"`
	FromAdmin bool      `json:"from_admin"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

type ticketDetail struct {
	ticket
	Messages []ticketMessage `json:"messages"`
}

func (h *Handler) listTickets(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Tickets.Own(c.Request.Context(), session.Current(c).ID, page)
	if err != nil {
		return nil, err
	}
	items := make([]ticket, len(rows))
	for i, r := range rows {
		items[i] = newTicket(r)
	}
	return httpx.List[ticket]{Items: items, Total: total}, nil
}

func (h *Handler) countUnreadTickets(c *gin.Context) (any, error) {
	count, err := h.Tickets.CountUnread(c.Request.Context(), session.Current(c).ID)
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
	t, rows, err := h.Tickets.OwnByID(c.Request.Context(), session.Current(c).ID, id, after)
	if err != nil {
		return nil, err
	}
	out := ticketDetail{newTicket(t), make([]ticketMessage, len(rows))}
	for i, r := range rows {
		out.Messages[i] = ticketMessage(r)
	}
	return out, nil
}

func (h *Handler) createTicket(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.TicketInput](c)
	if err != nil {
		return nil, err
	}
	id, err := h.Tickets.Create(c.Request.Context(), session.Current(c).ID, in)
	if err != nil {
		return nil, err
	}
	return gin.H{"id": id}, nil
}

func (h *Handler) replyTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	req, err := httpx.Bind[struct {
		Content string `json:"content"`
	}](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.Reply(c.Request.Context(), session.Current(c).ID, id, req.Content)
}

func (h *Handler) closeTicket(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Tickets.CloseOwn(c.Request.Context(), session.Current(c).ID, id)
}
