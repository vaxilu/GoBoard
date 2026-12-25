package admin

import (
	"time"

	"github.com/gin-gonic/gin"

	"goboard/internal/service"
)

type systemStatus struct {
	Problems      []service.Problem `json:"problems"`
	Version       string            `json:"version"`
	UptimeSeconds int64             `json:"uptime_seconds"`
	Database      databaseStatus    `json:"database"`
	Disk          *space            `json:"disk"`
	Memory        *space            `json:"memory"`
	ProcessMemory uint64            `json:"process_memory"`
	Queue         queueStatus       `json:"queue"`
	TrafficQueue  trafficQueue      `json:"traffic_queue"`
	Tasks         []scheduledTask   `json:"tasks"`
	Mail          mailStatus        `json:"mail"`
	Backup        backupStatus      `json:"backup"`
}

type databaseStatus struct {
	Version             string `json:"version"`
	LatencyMilliseconds int64  `json:"latency_ms"`
	InUse               int    `json:"in_use"`
	Open                int    `json:"open"`
	Max                 int    `json:"max"`
}

type space struct {
	Total     uint64 `json:"total"`
	Available uint64 `json:"available"`
}

type queueStatus struct {
	Pending      int64     `json:"pending"`
	Running      int64     `json:"running"`
	DoneHour     int64     `json:"done_hour"`
	FailedHour   int64     `json:"failed_hour"`
	DoneDay      int64     `json:"done_day"`
	FailedDay    int64     `json:"failed_day"`
	PerMinute    int64     `json:"per_minute"`
	DelaySeconds int64     `json:"delay_seconds"`
	Kinds        []jobKind `json:"kinds"`
}

type trafficQueue struct {
	Enabled      bool  `json:"enabled"`
	Connected    bool  `json:"connected"`
	Messages     int64 `json:"messages"`
	DelaySeconds int64 `json:"delay_seconds"`
}

type jobKind struct {
	Kind        string `json:"kind"`
	Total       int64  `json:"total"`
	Failed      int64  `json:"failed"`
	AverageWait int64  `json:"average_wait_ms"`
	AverageTime int64  `json:"average_time_ms"`
	MaxTime     int64  `json:"max_time_ms"`
}

type scheduledTask struct {
	Name            string     `json:"name"`
	IntervalSeconds int64      `json:"interval_seconds"`
	LastRunAt       *time.Time `json:"last_run_at"`
	LastError       string     `json:"last_error"`
	Overdue         bool       `json:"overdue"`
}

type mailStatus struct {
	Configured bool  `json:"configured"`
	SentHour   int64 `json:"sent_hour"`
	FailedHour int64 `json:"failed_hour"`
}

type backupStatus struct {
	Available    bool       `json:"available"`
	Enabled      bool       `json:"enabled"`
	RunningSince *time.Time `json:"running_since"`
	Latest       *backup    `json:"latest"`
}

func (h *Handler) systemStatus(c *gin.Context) (any, error) {
	s, err := h.System.Status(c.Request.Context())
	if err != nil {
		return nil, err
	}
	out := systemStatus{
		Problems: s.Problems, Version: s.Version, UptimeSeconds: int64(s.Uptime / time.Second), ProcessMemory: s.ProcessMemory,
		Database: databaseStatus{s.Database.Version, s.Database.Latency.Milliseconds(), s.Database.InUse, s.Database.Open, s.Database.Max},
		Disk:     (*space)(s.Disk), Memory: (*space)(s.Memory),
		Queue: queueStatus{
			Pending: s.Queue.Pending, Running: s.Queue.Running, DoneHour: s.Queue.DoneHour, FailedHour: s.Queue.FailedHour,
			DoneDay: s.Queue.DoneDay, FailedDay: s.Queue.FailedDay, PerMinute: s.Queue.FinishedMinute,
			DelaySeconds: int64(s.Queue.Delay / time.Second), Kinds: make([]jobKind, len(s.Queue.Kinds)),
		},
		TrafficQueue: trafficQueue{s.Traffic.Enabled, s.Traffic.Connected, s.Traffic.Messages, int64(s.Traffic.Delay / time.Second)},
		Tasks:        make([]scheduledTask, len(s.Tasks)),
		Mail:         mailStatus{s.MailConfigured, s.Mail.Total - s.Mail.Failed, s.Mail.Failed},
		Backup:       backupStatus{Available: s.Backup.Available, Enabled: s.Backup.Enabled, RunningSince: s.Backup.Running},
	}
	for i, k := range s.Queue.Kinds {
		out.Queue.Kinds[i] = jobKind(k)
	}
	for i, t := range s.Tasks {
		out.Tasks[i] = scheduledTask{t.Name, int64(t.Interval / time.Second), t.LastRunAt, t.LastError, t.Overdue}
	}
	if s.Backup.Latest != nil {
		out.Backup.Latest = new(backup(*s.Backup.Latest))
	}
	return out, nil
}
