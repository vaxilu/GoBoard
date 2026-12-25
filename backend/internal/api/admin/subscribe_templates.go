package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/subscribe"
)

type subscribeTemplateItem struct {
	Name       subscribe.Format `json:"name"`
	Customized bool             `json:"customized"`
	UpdatedAt  *time.Time       `json:"updated_at"`
}

func (h *Handler) listSubscribeTemplates(c *gin.Context) (any, error) {
	rows, err := h.SubscribeTemplates.List(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]subscribeTemplateItem, len(rows))
	for i, r := range rows {
		out[i] = subscribeTemplateItem{r.Name, r.UpdatedAt != nil, r.UpdatedAt}
	}
	return out, nil
}

type subscribeTemplate struct {
	subscribeTemplateItem
	Content   string   `json:"content"`
	Variables []string `json:"variables"`
}

func (h *Handler) getSubscribeTemplate(c *gin.Context) (any, error) {
	t, err := h.SubscribeTemplates.Get(c.Request.Context(), subscribe.Format(c.Param("name")))
	if err != nil {
		return nil, err
	}
	return subscribeTemplate{subscribeTemplateItem{t.Name, t.UpdatedAt != nil, t.UpdatedAt}, t.Content, t.Variables}, nil
}

type templateContent struct {
	Content string `json:"content"`
}

func (h *Handler) saveSubscribeTemplate(c *gin.Context) (any, error) {
	in, err := httpx.Bind[templateContent](c)
	if err != nil {
		return nil, err
	}
	return nil, h.SubscribeTemplates.Save(c.Request.Context(), subscribe.Format(c.Param("name")), in.Content)
}

func (h *Handler) resetSubscribeTemplate(c *gin.Context) (any, error) {
	return nil, h.SubscribeTemplates.Reset(c.Request.Context(), subscribe.Format(c.Param("name")))
}

func (h *Handler) previewSubscribeTemplate(c *gin.Context) (any, error) {
	in, err := httpx.Bind[templateContent](c)
	if err != nil {
		return nil, err
	}
	content, err := h.SubscribeTemplates.Preview(c.Request.Context(), subscribe.Format(c.Param("name")), in.Content)
	return templateContent{content}, err
}
