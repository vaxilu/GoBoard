package service

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"goboard/internal/httpx"
)

// Scheduler 按固定间隔执行周期任务。各任务互不影响，同一任务不会重叠执行。
type Scheduler struct {
	mu    sync.Mutex
	tasks []*scheduledTask
	// startedAt 是 Run 开始的时间
	startedAt time.Time
}

type scheduledTask struct {
	status TaskStatus
	run    func(context.Context) error
}

// TaskStatus 是周期任务最近一次执行的情况。
type TaskStatus struct {
	Name     string
	Interval time.Duration
	// LastRunAt 是最近一次执行结束的时间，尚未执行过时为 nil
	LastRunAt *time.Time
	// LastError 为空表示最近一次执行成功
	LastError string
	// Overdue 表示早该再次执行，但一直没有执行完
	Overdue bool
}

// overdue 允许晚一个间隔加一分钟，正常的执行时长不会超过它。
func (t *TaskStatus) overdue(startedAt, now time.Time) bool {
	if t.LastRunAt != nil {
		startedAt = *t.LastRunAt
	}
	return !startedAt.IsZero() && now.Sub(startedAt) > 2*t.Interval+time.Minute
}

func NewScheduler() *Scheduler { return &Scheduler{} }

// Every 注册周期任务，启动时先执行一次。必须在 Run 之前调用。
func (s *Scheduler) Every(interval time.Duration, name string, run func(context.Context) error) {
	s.tasks = append(s.tasks, &scheduledTask{status: TaskStatus{Name: name, Interval: interval}, run: run})
}

// Run 执行所有周期任务，ctx 结束后等待执行中的任务再返回。
func (s *Scheduler) Run(ctx context.Context) {
	s.mu.Lock()
	s.startedAt = time.Now()
	s.mu.Unlock()
	var running sync.WaitGroup
	defer running.Wait()
	for _, task := range s.tasks {
		running.Go(func() {
			ticker := time.NewTicker(task.status.Interval)
			defer ticker.Stop()
			for {
				s.execute(ctx, task)
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		})
	}
}

func (s *Scheduler) execute(ctx context.Context, task *scheduledTask) {
	err := task.call(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		slog.Error("定时任务失败", "task", task.status.Name, "err", err)
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	task.status.LastRunAt, task.status.LastError = &now, ""
	if err != nil {
		task.status.LastError = httpx.Text(err)
	}
}

func (t *scheduledTask) call(ctx context.Context) (err error) {
	defer func() {
		if v := recover(); v != nil {
			slog.Error("定时任务崩溃", "task", t.status.Name, "stack", string(debug.Stack()))
			err = fmt.Errorf("崩溃：%v", v)
		}
	}()
	return t.run(ctx)
}

// Status 返回各任务的状态，按注册顺序排列。
func (s *Scheduler) Status() []TaskStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]TaskStatus, len(s.tasks))
	for i, task := range s.tasks {
		out[i] = task.status
		out[i].Overdue = out[i].overdue(s.startedAt, time.Now())
	}
	return out
}
