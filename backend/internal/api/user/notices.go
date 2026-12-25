package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
)

type notice struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	ImageURL  string    `json:"image_url"`
	Tags      []string  `json:"tags"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type noticeDetail struct {
	notice
	Content string `json:"content"`
}

func (h *Handler) listNotices(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Notices.Visible(c.Request.Context(), page)
	if err != nil {
		return nil, err
	}
	items := make([]notice, len(rows))
	for i, r := range rows {
		items[i] = notice{r.ID, r.Title, r.ImageUrl, r.Tags, r.CreatedAt, r.UpdatedAt}
	}
	return httpx.List[notice]{Items: items, Total: total}, nil
}

type popup struct {
	ID int64 `json:"id"`
	// UpdatedAt 变化后，已看过的公告会再次弹出
	UpdatedAt time.Time `json:"updated_at"`
}

func (h *Handler) listPopups(c *gin.Context) (any, error) {
	rows, err := h.Notices.Popups(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := make([]popup, len(rows))
	for i, r := range rows {
		out[i] = popup(r)
	}
	return out, nil
}

func (h *Handler) getNotice(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	n, err := h.Notices.VisibleByID(c.Request.Context(), id)
	if err != nil {
		return nil, err
	}
	return noticeDetail{notice{n.ID, n.Title, n.ImageUrl, n.Tags, n.CreatedAt, n.UpdatedAt}, n.Content}, nil
}
