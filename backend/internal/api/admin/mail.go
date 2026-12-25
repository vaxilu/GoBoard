package admin

import (
	"cmp"
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
	"goboard/internal/service"
)

type mailTemplateItem struct {
	Name       service.MailTemplate `json:"name"`
	Subject    string               `json:"subject"`
	Customized bool                 `json:"customized"`
	UpdatedAt  *time.Time           `json:"updated_at"`
}

func (h *Handler) listMailTemplates(c *gin.Context) (any, error) {
	rows, err := h.Mailer.Templates(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]mailTemplateItem, len(rows))
	for i, r := range rows {
		out[i] = mailTemplateItem{r.Name, r.Subject, r.UpdatedAt != nil, r.UpdatedAt}
	}
	return out, nil
}

type mailVariable struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Example  string `json:"example"`
}

type mailTemplate struct {
	mailTemplateItem
	Content   string         `json:"content"`
	Variables []mailVariable `json:"variables"`
}

func (h *Handler) getMailTemplate(c *gin.Context) (any, error) {
	t, err := h.Mailer.Template(c.Request.Context(), service.MailTemplate(c.Param("name")))
	if err != nil {
		return nil, err
	}
	out := mailTemplate{mailTemplateItem: mailTemplateItem{t.Name, t.Subject, t.UpdatedAt != nil, t.UpdatedAt}, Content: t.Content}
	for _, v := range t.Variables {
		out.Variables = append(out.Variables, mailVariable{v.Name, v.Required, v.Example})
	}
	return out, nil
}

func (h *Handler) saveMailTemplate(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.MailContent](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Mailer.SaveTemplate(c.Request.Context(), service.MailTemplate(c.Param("name")), in)
}

func (h *Handler) resetMailTemplate(c *gin.Context) (any, error) {
	return nil, h.Mailer.ResetTemplate(c.Request.Context(), service.MailTemplate(c.Param("name")))
}

func (h *Handler) previewMailTemplate(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.MailContent](c)
	if err != nil {
		return nil, err
	}
	return h.Mailer.Preview(service.MailTemplate(c.Param("name")), in)
}

// testMailTemplate 没有指定收件人时发给当前管理员。
func (h *Handler) testMailTemplate(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		Email string `json:"email"`
	}](c)
	if err != nil {
		return nil, err
	}
	to := cmp.Or(req.Email, session.Current(c).Email)
	return nil, h.Mailer.SendTest(c.Request.Context(), service.MailTemplate(c.Param("name")), to)
}

type mailLog struct {
	ID        int64     `json:"id"`
	Email     string    `json:"email"`
	Template  string    `json:"template"`
	Subject   string    `json:"subject"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) listMailLogs(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Mailer.Logs(c.Request.Context(), service.MailLogFilter{
		Email: c.Query("q"), Template: service.MailTemplate(c.Query("template")), Status: c.Query("status"),
	}, page)
	if err != nil {
		return nil, err
	}
	items := make([]mailLog, len(rows))
	for i, r := range rows {
		r.Error = service.TranslateMailError(r.Error, httpx.Translator(c))
		items[i] = mailLog(r)
	}
	return httpx.List[mailLog]{Items: items, Total: total}, nil
}

func (h *Handler) broadcastMail(c *gin.Context) (any, error) {
	req, err := httpx.Bind[struct {
		RequestID service.RequestID `json:"request_id"`
		userScope
		Subject string `json:"subject"`
		Content string `json:"content"`
	}](c)
	if err != nil {
		return nil, err
	}
	n, err := h.Mailer.Broadcast(c.Request.Context(), session.Current(c).ID, service.Broadcast{
		RequestID: req.RequestID, UserScope: req.scope(), MailContent: service.MailContent{Subject: req.Subject, Content: req.Content},
	})
	return gin.H{"recipients": n}, err
}

type broadcastItem struct {
	ID        int64     `json:"id"`
	Subject   string    `json:"subject"`
	Status    string    `json:"status"`
	Total     int64     `json:"total"`
	Processed int64     `json:"processed"`
	CreatedAt time.Time `json:"created_at"`
}

func (h *Handler) listBroadcasts(c *gin.Context) (any, error) {
	rows, err := h.Mailer.Broadcasts(c.Request.Context())
	out := make([]broadcastItem, len(rows))
	for i, r := range rows {
		out[i] = broadcastItem(r)
	}
	return out, err
}

func (h *Handler) stopBroadcast(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Mailer.StopBroadcast(c.Request.Context(), id)
}
