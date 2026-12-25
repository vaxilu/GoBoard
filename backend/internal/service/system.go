package service

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"slices"
	"strings"
	"time"

	"goboard/internal/queue"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// System 汇总服务的运行状况。
type System struct {
	store     *store.Store
	jobs      *Jobs
	scheduler *Scheduler
	mailer    *Mailer
	backups   *Backups
	traffic   *queue.Queue
	startedAt time.Time
}

func NewSystem(s *store.Store, jobs *Jobs, scheduler *Scheduler, mailer *Mailer, backups *Backups, traffic *queue.Queue) *System {
	return &System{store: s, jobs: jobs, scheduler: scheduler, mailer: mailer, backups: backups, traffic: traffic, startedAt: time.Now()}
}

// SystemStatus 是某一时刻的运行状况。
type SystemStatus struct {
	// Problems 是需要管理员处理的异常
	Problems []Problem
	Version  string
	Uptime   time.Duration
	Database DatabaseStatus
	// Disk 是备份目录所在的磁盘，没有设置时为工作目录；Disk、Memory 无法读取时为 nil
	Disk   *Space
	Memory *Space
	// ProcessMemory 是本程序占用的内存
	ProcessMemory uint64
	Queue         QueueStatus
	// Traffic 是等待入账的流量
	Traffic queue.Status
	Tasks   []TaskStatus
	// MailConfigured 表示已设置发件服务器，Mail 是最近一小时的发送结果
	MailConfigured bool
	Mail           db.MailStatsRow
	Backup         BackupStatus
}

type DatabaseStatus struct {
	Version string
	Latency time.Duration
	// InUse、Open 是使用中和已建立的连接数，Max 是上限
	InUse, Open, Max int
}

type QueueStatus struct {
	db.JobStatsRow
	// Delay 是最早到期的任务已经等待的时间
	Delay time.Duration
	// Kinds 是最近一小时结束的任务
	Kinds []db.JobKindStatsRow
}

type BackupStatus struct {
	Available bool
	Enabled   bool
	Running   *time.Time
	// Unreadable 表示无法读取备份目录，此时没有 Latest 和 SucceededAt
	Unreadable bool
	// Latest 是最近一次备份，没有时为 nil
	Latest *Backup
	// SucceededAt 是最近一次成功的备份的开始时间，没有时为 nil
	SucceededAt *time.Time
}

// ProblemKind 是异常的类型。
type ProblemKind string

const (
	ProblemQueueDelayed        ProblemKind = "queue_delayed"
	ProblemJobsFailed          ProblemKind = "jobs_failed"
	ProblemTaskOverdue         ProblemKind = "task_overdue"
	ProblemTaskFailed          ProblemKind = "task_failed"
	ProblemDatabaseBusy        ProblemKind = "database_busy"
	ProblemDiskLow             ProblemKind = "disk_low"
	ProblemMemoryLow           ProblemKind = "memory_low"
	ProblemMailFailed          ProblemKind = "mail_failed"
	ProblemBackupUnavailable   ProblemKind = "backup_unavailable"
	ProblemBackupFailed        ProblemKind = "backup_failed"
	ProblemBackupUnreadable    ProblemKind = "backup_unreadable"
	ProblemBackupStale         ProblemKind = "backup_stale"
	ProblemUploadFailed        ProblemKind = "upload_failed"
	ProblemTrafficQueueDown    ProblemKind = "traffic_queue_down"
	ProblemTrafficQueueDelayed ProblemKind = "traffic_queue_delayed"
)

type Problem struct {
	Kind ProblemKind `json:"kind"`
	// Name 是周期任务的名称
	Name string `json:"name,omitempty"`
	// Count 是失败的数量，或排队的分钟数
	Count int64 `json:"count,omitempty"`
}

const (
	// maxQueueDelay 是任务到期后仍未开始，或流量收到后仍未入账的正常时间
	maxQueueDelay = 5 * time.Minute
	// minMailFailures 是判断发件异常所需的失败次数，个别收件地址无效不算
	minMailFailures = 5
	// maxBackupAge 比每天一次多留 2 小时，夏令时切换和备份耗时不会误报
	maxBackupAge = 26 * time.Hour
)

// Status 读取当前状况，每次打开页面时执行。任务统计读取整张 job 表，其中已完成的任务只保留一天；邮件只读取最近一小时。
func (s *System) Status(ctx context.Context) (*SystemStatus, error) {
	out := &SystemStatus{Version: s.version(), Uptime: time.Since(s.startedAt), Tasks: s.scheduler.Status(), ProcessMemory: s.memory(), Traffic: s.traffic.Status()}
	start := time.Now()
	if err := s.store.DB.QueryRowContext(ctx, "SELECT VERSION()").Scan(&out.Database.Version); err != nil {
		return nil, err
	}
	out.Database.Latency = time.Since(start)
	pool := s.store.DB.Stats()
	out.Database.InUse, out.Database.Open, out.Database.Max = pool.InUse, pool.OpenConnections, pool.MaxOpenConnections

	var err error
	if out.Queue.JobStatsRow, err = s.jobs.Stats(ctx); err != nil {
		return nil, err
	}
	if out.Queue.Delay, err = s.jobs.Delay(ctx); err != nil {
		return nil, err
	}
	if out.Queue.Kinds, err = s.jobs.KindStats(ctx); err != nil {
		return nil, err
	}
	out.MailConfigured = s.mailer.Available()
	if out.Mail, err = s.store.MailStats(ctx, time.Now().UTC().Add(-time.Hour)); err != nil {
		return nil, err
	}
	out.Backup = s.backups.Status()
	if out.Disk, err = diskSpace(s.backups.config.Dir); err != nil {
		out.Disk, _ = diskSpace(".")
	}
	if f, err := os.Open("/proc/meminfo"); err == nil {
		out.Memory = readMemory(f)
		f.Close()
	}
	out.Problems = out.findProblems()
	return out, nil
}

func (s *SystemStatus) findProblems() []Problem {
	problems := []Problem{}
	add := func(found bool, p Problem) {
		if found {
			problems = append(problems, p)
		}
	}
	add(s.Database.InUse >= s.Database.Max, Problem{Kind: ProblemDatabaseBusy})
	add(s.Disk.low(), Problem{Kind: ProblemDiskLow})
	add(s.Memory.low(), Problem{Kind: ProblemMemoryLow})
	for _, task := range s.Tasks {
		add(task.Overdue, Problem{Kind: ProblemTaskOverdue, Name: task.Name})
		add(task.LastError != "", Problem{Kind: ProblemTaskFailed, Name: task.Name})
	}
	add(s.Queue.Delay > maxQueueDelay, Problem{Kind: ProblemQueueDelayed, Count: int64(s.Queue.Delay / time.Minute)})
	add(s.Traffic.Enabled && !s.Traffic.Connected, Problem{Kind: ProblemTrafficQueueDown})
	add(s.Traffic.Delay > maxQueueDelay, Problem{Kind: ProblemTrafficQueueDelayed, Count: int64(s.Traffic.Delay / time.Minute)})
	// 个别收件地址无效时 mail.send 也会失败，发件异常由 ProblemMailFailed 判断
	failed := int64(0)
	for _, kind := range s.Queue.Kinds {
		if kind.Kind != mailJob {
			failed += kind.Failed
		}
	}
	add(failed > 0, Problem{Kind: ProblemJobsFailed, Count: failed})
	add(s.Mail.Failed >= minMailFailures && s.Mail.Failed*2 >= s.Mail.Total, Problem{Kind: ProblemMailFailed, Count: s.Mail.Failed})
	add(s.Backup.Enabled && !s.Backup.Available, Problem{Kind: ProblemBackupUnavailable})
	add(s.Backup.Unreadable, Problem{Kind: ProblemBackupUnreadable})
	stale := s.Backup.SucceededAt == nil || time.Since(*s.Backup.SucceededAt) > maxBackupAge
	add(s.Backup.Enabled && s.Backup.Available && !s.Backup.Unreadable && s.Backup.Running == nil && stale, Problem{Kind: ProblemBackupStale})
	if latest := s.Backup.Latest; latest != nil {
		add(latest.Failure != "", Problem{Kind: ProblemBackupFailed})
		add(latest.Failure == "" && latest.Upload == UploadFailed, Problem{Kind: ProblemUploadFailed})
	}
	return problems
}

// low 表示剩余不足 10%。
func (s *Space) low() bool { return s != nil && s.Available < s.Total/10 }

// Status 返回备份的概况。
func (b *Backups) Status() BackupStatus {
	records, err := b.known(time.Now())
	out := BackupStatus{Available: b.Available(), Enabled: b.settings.Get().Backup.Enabled, Running: b.Running(), Unreadable: err != nil}
	if len(records) > 0 {
		out.Latest = records[0]
	}
	if i := slices.IndexFunc(records, func(r *Backup) bool { return r.Failure == "" }); i >= 0 {
		out.SucceededAt = &records[i].StartedAt
	}
	return out
}

// version 是编译时写入的版本，由 Git 标签或提交得出，直接用 go run 启动时没有。
func (*System) version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return strings.Trim(info.Main.Version, "()")
	}
	return ""
}

func (*System) memory() uint64 {
	samples := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(samples)
	return samples[0].Value.Uint64() - samples[1].Value.Uint64()
}

// readMemory 解析 Linux 的 /proc/meminfo，缺少需要的字段时返回 nil。
func readMemory(r io.Reader) *Space {
	values := map[string]uint64{}
	for lines := bufio.NewScanner(r); lines.Scan(); {
		var name string
		var kilobytes uint64
		if n, _ := fmt.Sscanf(lines.Text(), "%s %d kB", &name, &kilobytes); n == 2 {
			values[name] = kilobytes << 10
		}
	}
	space := &Space{Total: values["MemTotal:"], Available: values["MemAvailable:"]}
	if space.Total == 0 {
		return nil
	}
	return space
}
