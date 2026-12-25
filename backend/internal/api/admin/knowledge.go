package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

type article struct {
	ID        int64     `json:"id"`
	Language  string    `json:"language"`
	Category  string    `json:"category"`
	Title     string    `json:"title"`
	Visible   bool      `json:"visible"`
	UpdatedAt time.Time `json:"updated_at"`
}

type articleDetail struct {
	article
	Body string `json:"body"`
}

func (h *Handler) listKnowledge(c *gin.Context) (any, error) {
	rows, err := h.Store.ListKnowledge(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]article, len(rows))
	for i, r := range rows {
		out[i] = article(r)
	}
	return out, nil
}

func (h *Handler) getKnowledge(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	a, err := h.Knowledge.Get(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	return articleDetail{article{a.ID, a.Language, a.Category, a.Title, a.Visible, a.UpdatedAt}, a.Body}, nil
}

func (h *Handler) createKnowledge(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.KnowledgeInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Knowledge.Create(c.Request.Context(), in))
}

func (h *Handler) updateKnowledge(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.KnowledgeInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Knowledge.Update(c.Request.Context(), id, in)
}

func (h *Handler) setKnowledgeVisible(c *gin.Context) (any, error) {
	id, in, err := bindWithID[visibleInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Knowledge.SetVisible(c.Request.Context(), id, in.Visible)
}

func (h *Handler) deleteKnowledge(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Knowledge.Delete(c.Request.Context(), id)
}

func (h *Handler) sortKnowledge(c *gin.Context) (any, error) {
	in, err := httpx.Bind[sortInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Knowledge.Sort(c.Request.Context(), in.IDs)
}
