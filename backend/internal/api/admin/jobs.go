package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/httpx"
	"goboard/internal/service"
)

type job struct {
	ID         int64      `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Attempts   int32      `json:"attempts"`
	RunAt      time.Time  `json:"run_at"`
	LastError  string     `json:"last_error"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

func (h *Handler) listJobs(c *gin.Context) (any, error) {
	page, err := httpx.NewPage(c)
	if err != nil {
		return nil, err
	}
	rows, total, err := h.Jobs.List(c.Request.Context(), service.JobStatus(c.Query("status")), c.Query("kind"), page)
	if err != nil {
		return nil, err
	}
	items := make([]job, len(rows))
	for i, r := range rows {
		items[i] = job(r)
	}
	return httpx.List[job]{Items: items, Total: total}, nil
}

func (h *Handler) retryJob(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Jobs.Retry(c.Request.Context(), id)
}

func (h *Handler) deleteJob(c *gin.Context) (any, error) {
	id, err := httpx.ID(c)
	if err != nil {
		return nil, err
	}
	return nil, h.Jobs.Delete(c.Request.Context(), id)
}
