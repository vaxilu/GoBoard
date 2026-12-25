package user

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/httpx"
)

type article struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type articleDetail struct {
	article
	Language string `json:"language"`
	Category string `json:"category"`
	Body     string `json:"body"`
}

type articleCategory struct {
	Name     string    `json:"name"`
	Articles []article `json:"articles"`
}

func (h *Handler) listKnowledge(c *gin.Context) (any, error) {
	language, rows, err := h.Knowledge.Search(c.Request.Context(), session.Current(c), c.Query("language"), c.Query("q"))
	if err != nil {
		return nil, err
	}
	categories, index := []articleCategory{}, map[string]int{}
	for _, r := range rows {
		i, ok := index[r.Category]
		if !ok {
			i = len(categories)
			index[r.Category] = i
			categories = append(categories, articleCategory{Name: r.Category})
		}
		categories[i].Articles = append(categories[i].Articles, article{r.ID, r.Title, r.UpdatedAt})
	}
	return gin.H{"language": language, "categories": categories}, nil
}

func (h *Handler) getKnowledge(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	a, err := h.Knowledge.Read(c.Request.Context(), session.Current(c), id)
	if err != nil {
		return nil, err
	}
	return articleDetail{article{a.ID, a.Title, a.UpdatedAt}, a.Language, a.Category, a.Body}, nil
}
