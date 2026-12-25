package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/service"
)

type backup struct {
	Name       string    `json:"name"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Size       int64     `json:"size"`
	// Failure 为空表示成功
	Failure service.BackupFailure `json:"failure"`
	Detail  string                `json:"detail"`
	Upload  service.BackupUpload  `json:"upload"`
}

type backupList struct {
	// Available 为 false 时没有设置备份目录
	Available bool `json:"available"`
	// RunningSince 是正在执行的备份的开始时间
	RunningSince *time.Time `json:"running_since"`
	Items        []backup   `json:"items"`
}

func (h *Handler) listBackups(*gin.Context) (any, error) {
	records, err := h.Backups.List()
	if err != nil {
		return nil, err
	}
	out := backupList{Available: h.Backups.Available(), RunningSince: h.Backups.Running(), Items: make([]backup, len(records))}
	for i, r := range records {
		out.Items[i] = backup(*r)
	}
	return out, nil
}

func (h *Handler) startBackup(*gin.Context) (any, error) { return nil, h.Backups.Start() }

func (h *Handler) deleteBackup(c *gin.Context) (any, error) {
	return nil, h.Backups.Delete(c.Param("name"))
}
