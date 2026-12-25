package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

type notice struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Tags      []string  `json:"tags"`
	Popup     bool      `json:"popup"`
	Visible   bool      `json:"visible"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type noticeDetail struct {
	notice
	Content  string `json:"content"`
	ImageURL string `json:"image_url"`
}

func (h *Handler) listNotices(c *gin.Context) (any, error) {
	rows, err := h.Store.ListNotices(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]notice, len(rows))
	for i, r := range rows {
		out[i] = notice{r.ID, r.Title, r.Tags, r.Popup, r.Visible, r.CreatedAt, r.UpdatedAt}
	}
	return out, nil
}

func (h *Handler) getNotice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	n, err := h.Notices.Get(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	return noticeDetail{
		notice:  notice{n.ID, n.Title, n.Tags, n.Popup, n.Visible, n.CreatedAt, n.UpdatedAt},
		Content: n.Content, ImageURL: n.ImageUrl,
	}, nil
}

func (h *Handler) createNotice(c *gin.Context) (any, error) {
	in, err := httpx.Bind[service.NoticeInput](c)
	if err != nil {
		return nil, err
	}
	return newID(h.Notices.Create(c.Request.Context(), in))
}

func (h *Handler) updateNotice(c *gin.Context) (any, error) {
	id, in, err := bindWithID[service.NoticeInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Notices.Update(c.Request.Context(), id, in)
}

type visibleInput struct {
	Visible bool `json:"visible"`
}

func (h *Handler) setNoticeVisible(c *gin.Context) (any, error) {
	id, in, err := bindWithID[visibleInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Notices.SetVisible(c.Request.Context(), id, in.Visible)
}

func (h *Handler) deleteNotice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Notices.Delete(c.Request.Context(), id)
}

type sortInput struct {
	IDs []int64 `json:"ids"`
}

func (h *Handler) sortNotices(c *gin.Context) (any, error) {
	in, err := httpx.Bind[sortInput](c)
	if err != nil {
		return nil, err
	}
	return nil, h.Notices.Sort(c.Request.Context(), in.IDs)
}
