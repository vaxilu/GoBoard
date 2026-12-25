package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type JobStatus string

const (
	JobPending JobStatus = "pending"
	JobRunning JobStatus = "running"
	JobDone    JobStatus = "done"
	JobFailed  JobStatus = "failed"
)

func (s JobStatus) valid() bool {
	switch s {
	case JobPending, JobRunning, JobDone, JobFailed:
		return true
	default:
		return false
	}
}

// JobPriority 决定到期任务的执行顺序，高优先级的先执行。
type JobPriority int8

const (
	// JobBulk 用于群发、提醒等大量且不着急的任务
	JobBulk JobPriority = -1
	// JobNormal 是默认的优先级
	JobNormal JobPriority = 0
	// JobUrgent 用于用户正在等待结果的任务，如发送验证码
	JobUrgent JobPriority = 1
)

const (
	jobConcurrency = 4
	// jobUrgentConcurrency 是另外为 JobUrgent 保留的并发，其他任务全部卡住时仍能执行
	jobUrgentConcurrency = 1
	jobMaxAttempts       = 8
	jobTimeout           = 5 * time.Minute
	// jobLease 必须长于 jobTimeout，否则仍在执行的任务会被重新领取
	jobLease = jobTimeout + time.Minute
	// jobPollInterval 是没有新任务通知时检查数据库的间隔
	jobPollInterval = 30 * time.Second
	// jobShutdownGrace 是退出时等待执行中任务的时间，超过后取消，稍后重试
	jobShutdownGrace = 30 * time.Second
	jobMaxErrorRunes = 1000
	jobMaxKeyLength  = 128
)

// Jobs 是存储在数据库中的任务队列，任务至少执行一次，处理函数需要能够重复执行。
type Jobs struct {
	store    *store.Store
	handlers map[string]func(context.Context, json.RawMessage) error
	pools    []jobPool
}

// jobPool 是一组并发，只执行 priorities 中的任务，排在前面的优先。
type jobPool struct {
	priorities []JobPriority
	size       int
	wakeup     chan struct{}
}

func NewJobs(s *store.Store) *Jobs {
	return &Jobs{
		store:    s,
		handlers: map[string]func(context.Context, json.RawMessage) error{},
		pools: []jobPool{
			{[]JobPriority{JobUrgent, JobNormal, JobBulk}, jobConcurrency, make(chan struct{}, 1)},
			{[]JobPriority{JobUrgent}, jobUrgentConcurrency, make(chan struct{}, 1)},
		},
	}
}

type permanentError struct{ error }

func (e permanentError) Unwrap() error { return e.error }

// Permanent 标记重试也不会成功的错误，处理函数返回它时任务直接失败。
func Permanent(err error) error { return permanentError{err} }

// postponedError 要求任务在指定时间再执行。
type postponedError struct{ until time.Time }

func (e postponedError) Error() string { return "推迟到 " + e.until.Format(time.RFC3339) }

// Postpone 表示现在不适合执行，处理函数返回它时任务推迟到 until，本次执行不计入次数，也不算失败。
func Postpone(until time.Time) error { return postponedError{until} }

// Handle 注册一类任务的处理函数，必须在 Run 之前调用。
func (j *Jobs) Handle[T any](kind string, fn func(ctx context.Context, payload T) error) {
	if _, ok := j.handlers[kind]; ok {
		panic("重复注册任务：" + kind)
	}
	j.handlers[kind] = func(ctx context.Context, raw json.RawMessage) error {
		var payload T
		if err := json.Unmarshal(raw, &payload); err != nil {
			return Permanent(fmt.Errorf("任务内容不正确：%w", err))
		}
		return fn(ctx, payload)
	}
}

type JobOptions struct {
	// RunAt 是最早执行时间，零值表示立即执行
	RunAt    time.Time
	Priority JobPriority
	// Key 不为空时用于去重：同类型同 Key 的任务尚未开始执行时，再次加入不生效，
	// 保留先加入的内容和执行时间。开始执行后 Key 即释放，失败后等待重试的任务也不参与去重。
	// 最长 128 字节，只能包含可见的 ASCII 字符。
	Key string
}

// Enqueue 新增任务。q 属于事务时，任务随事务一起提交或回滚。
// payload 编码为 JSON，其中不能有 time.Duration 和非法 UTF-8 的字符串，否则返回错误。
func (j *Jobs) Enqueue(ctx context.Context, q *db.Queries, kind string, payload any, opts JobOptions) error {
	if _, ok := j.handlers[kind]; !ok {
		return fmt.Errorf("未注册的任务：%s", kind)
	}
	if len(opts.Key) > jobMaxKeyLength || !isVisibleASCII(opts.Key) {
		return fmt.Errorf("任务 %s 的去重键不正确：%q", kind, opts.Key)
	}
	raw, err := marshalStored(payload)
	if err != nil {
		return err
	}
	if opts.RunAt.IsZero() {
		opts.RunAt = time.Now()
	}
	err = q.EnqueueJob(ctx, db.EnqueueJobParams{
		Kind: kind, DedupeKey: sql.NullString{String: opts.Key, Valid: opts.Key != ""}, Payload: raw,
		Priority: int8(opts.Priority), RunAt: jobTime(opts.RunAt),
	})
	if err != nil {
		return err
	}
	j.store.AfterCommit(q, j.wake)
	return nil
}

func (j *Jobs) wake() {
	for _, pool := range j.pools {
		select {
		case pool.wakeup <- struct{}{}:
		default:
		}
	}
}

// jobTime 截到毫秒，数据库会四舍五入，进位后立即执行的任务会变成将来的任务。
func jobTime(t time.Time) time.Time { return t.UTC().Truncate(time.Millisecond) }

// Run 领取并执行任务，ctx 结束后等待执行中的任务再返回。
func (j *Jobs) Run(ctx context.Context) {
	work, cancel := context.WithCancel(context.WithoutCancel(ctx))
	defer cancel()
	var running sync.WaitGroup
	defer func() {
		stop := time.AfterFunc(jobShutdownGrace, cancel)
		defer stop.Stop()
		running.Wait()
	}()

	var pools sync.WaitGroup
	for _, pool := range j.pools {
		pools.Go(func() { j.dispatch(ctx, work, &running, pool) })
	}
	pools.Wait()
}

// dispatch 用一组并发领取任务，直到 ctx 结束。任务在 work 中执行。
func (j *Jobs) dispatch(ctx, work context.Context, running *sync.WaitGroup, pool jobPool) {
	slots := make(chan struct{}, pool.size)
	for {
		select {
		case <-ctx.Done():
			return
		case slots <- struct{}{}:
		}
		job, wait, err := j.claim(ctx, pool.priorities)
		if err != nil && ctx.Err() == nil {
			slog.Error("领取任务失败", "err", err)
		}
		if job != nil {
			running.Go(func() {
				defer func() { <-slots }()
				j.execute(work, job)
			})
			continue
		}
		<-slots
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-pool.wakeup:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// claim 领取一个到期的任务。没有时返回 nil 和到下次检查的等待时间。
func (j *Jobs) claim(ctx context.Context, priorities []JobPriority) (*db.NextJobRow, time.Duration, error) {
	now := jobTime(time.Now())
	var job *db.NextJobRow
	err := j.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		job = nil
		var row db.NextJobRow
		err := sql.ErrNoRows
		for _, p := range priorities {
			if row, err = q.NextJob(ctx, db.NextJobParams{Priority: int8(p), Now: now}); !errors.Is(err, sql.ErrNoRows) {
				break
			}
		}
		if err != nil {
			return err
		}
		lease := now.Add(jobLease)
		if err := q.StartJob(ctx, db.StartJobParams{StartedAt: &now, LeaseUntil: &lease, ID: row.ID}); err != nil {
			return err
		}
		row.Attempts++
		job = &row
		return nil
	})
	if err == nil {
		return job, 0, nil
	}
	// 提交失败时不能确定是否领取成功，不执行；实际已领取的在租约过期后恢复
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, jobPollInterval, err
	}
	values := make([]int8, len(priorities))
	for i, p := range priorities {
		values[i] = int8(p)
	}
	next, err := j.store.NextJobTime(ctx, values)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, jobPollInterval, nil
	}
	if err != nil {
		return nil, jobPollInterval, err
	}
	wait := time.Until(next)
	if wait <= 0 {
		// 到期的任务正被其他事务锁定
		wait = time.Second
	}
	return nil, min(wait, jobPollInterval), nil
}

// RecoverExpired 处理租约过期的任务，它们的执行者已经崩溃。由定时任务调用。
func (j *Jobs) RecoverExpired(ctx context.Context) error {
	const message = "执行中断"
	now := jobTime(time.Now())
	return j.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		err := q.FailExpiredJobs(ctx, db.FailExpiredJobsParams{Error: message, Now: &now, MaxAttempts: jobMaxAttempts})
		if err != nil {
			return err
		}
		j.store.AfterCommit(q, j.wake)
		return q.RequeueExpiredJobs(ctx, db.RequeueExpiredJobsParams{Error: message, Now: &now, MaxAttempts: jobMaxAttempts})
	})
}

func (j *Jobs) execute(ctx context.Context, job *db.NextJobRow) {
	err := j.call(ctx, job)
	interrupted := err != nil && ctx.Err() != nil
	// 退出时 ctx 可能已取消，结果仍要保存
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	now := jobTime(time.Now())
	var permanent permanentError
	var postponed postponedError
	var save func(q *db.Queries) error
	switch {
	case err == nil:
		save = func(q *db.Queries) error {
			return q.CompleteJob(ctx, db.CompleteJobParams{FinishedAt: &now, ID: job.ID, Attempts: job.Attempts})
		}
	case errors.As(err, &postponed):
		save = func(q *db.Queries) error {
			// 队列计算等待时间时没有包括这个任务
			j.store.AfterCommit(q, j.wake)
			return q.DeferJob(ctx, db.DeferJobParams{RunAt: jobTime(postponed.until), ID: job.ID, Attempts: job.Attempts})
		}
	case interrupted:
		slog.Warn("退出时中断任务，下次启动后重试", "kind", job.Kind, "job", job.ID, "err", MaskEmails(err.Error()))
		save = func(q *db.Queries) error {
			return q.PostponeJob(ctx, db.PostponeJobParams{LastError: jobError(err), RunAt: now, ID: job.ID, Attempts: job.Attempts})
		}
	case errors.As(err, &permanent) || job.Attempts >= jobMaxAttempts:
		slog.Error("任务失败", "kind", job.Kind, "job", job.ID, "err", MaskEmails(err.Error()))
		save = func(q *db.Queries) error {
			return q.FailJob(ctx, db.FailJobParams{LastError: jobError(err), FinishedAt: &now, ID: job.ID, Attempts: job.Attempts})
		}
	default:
		slog.Warn("任务失败，稍后重试", "kind", job.Kind, "job", job.ID, "attempts", job.Attempts, "err", MaskEmails(err.Error()))
		save = func(q *db.Queries) error {
			return q.PostponeJob(ctx, db.PostponeJobParams{
				LastError: jobError(err), RunAt: now.Add(jobBackoff(job.Attempts)), ID: job.ID, Attempts: job.Attempts,
			})
		}
	}
	// 与恢复过期任务、清理等语句可能死锁，由 Tx 重试
	if err := j.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error { return save(q) }); err != nil {
		slog.Error("保存任务结果失败", "kind", job.Kind, "job", job.ID, "err", MaskEmails(err.Error()))
	}
}

func (j *Jobs) call(ctx context.Context, job *db.NextJobRow) (err error) {
	handler, ok := j.handlers[job.Kind]
	if !ok {
		return Permanent(errors.New("未注册的任务"))
	}
	ctx, cancel := context.WithTimeout(ctx, jobTimeout)
	defer cancel()
	defer func() {
		if v := recover(); v != nil {
			slog.Error("任务崩溃", "kind", job.Kind, "job", job.ID, "panic", v, "stack", string(debug.Stack()))
			err = fmt.Errorf("任务崩溃：%v", v)
		}
	}()
	return handler(ctx, job.Payload)
}

// jobBackoff 是第 attempts 次失败后的等待时间，从 30 秒开始翻倍，最后一次约 32 分钟。
func jobBackoff(attempts int32) time.Duration { return 30 * time.Second << (attempts - 1) }

var emailInText = regexp.MustCompile(`([^\s<>"'(),:;@])[^\s<>"'(),:;@]*@([^\s<>"'(),:;@]+)`)

// MaskEmails 遮盖文字中的邮箱，只保留首字母和域名，用于程序日志和向其他用户显示。
func MaskEmails(s string) string { return emailInText.ReplaceAllString(s, "$1***@$2") }

func jobError(err error) string { return truncateRunes(err.Error(), jobMaxErrorRunes) }

func (j *Jobs) Stats(ctx context.Context) (db.JobStatsRow, error) {
	now := jobTime(time.Now())
	minute, hour, day := now.Add(-time.Minute), now.Add(-time.Hour), now.Add(-jobDoneRetention)
	return j.store.JobStats(ctx, db.JobStatsParams{MinuteAgo: &minute, HourAgo: &hour, DayAgo: &day})
}

// KindStats 按类型统计最近一小时结束的任务，执行最久的排在前面。
func (j *Jobs) KindStats(ctx context.Context) ([]db.JobKindStatsRow, error) {
	since := jobTime(time.Now().Add(-time.Hour))
	return j.store.JobKindStats(ctx, &since)
}

// Delay 返回最早到期的任务已经等待的时间，没有到期的任务时为 0。
func (j *Jobs) Delay(ctx context.Context) (time.Duration, error) {
	next, err := j.store.NextJobTime(ctx, []int8{int8(JobUrgent), int8(JobNormal), int8(JobBulk)})
	if err != nil {
		return 0, ignoreNoRows(err)
	}
	return max(time.Since(next), 0), nil
}

// List 按状态和类型筛选任务，空串表示不限。
func (j *Jobs) List(ctx context.Context, status JobStatus, kind string, page httpx.Page) ([]db.ListJobsRow, int64, error) {
	if status != "" && !status.valid() {
		return nil, 0, httpx.Invalid("任务状态不正确")
	}
	// kind 列只含 ASCII，其他字符不可能匹配，直接查询会触发字符集冲突
	if !isVisibleASCII(kind) {
		return nil, 0, nil
	}
	total, err := j.store.CountJobs(ctx, db.CountJobsParams{Status: string(status), Kind: kind})
	if err != nil {
		return nil, 0, err
	}
	rows, err := j.store.ListJobs(ctx, db.ListJobsParams{Status: string(status), Kind: kind, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// Retry 让失败的任务重新执行。
func (j *Jobs) Retry(ctx context.Context, id int64) error {
	return j.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		status, err := q.LockJob(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if JobStatus(status) != JobFailed {
			return httpx.Conflict("只能重试失败的任务")
		}
		j.store.AfterCommit(q, j.wake)
		return q.RetryJob(ctx, db.RetryJobParams{RunAt: jobTime(time.Now()), ID: id})
	})
}

func (j *Jobs) Delete(ctx context.Context, id int64) error {
	return j.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		status, err := q.LockJob(ctx, id)
		if err != nil {
			return notFound(err)
		}
		if JobStatus(status) == JobRunning {
			return httpx.Conflict("任务正在执行，不能删除")
		}
		return q.DeleteJob(ctx, id)
	})
}

const (
	jobDoneRetention   = 24 * time.Hour
	jobFailedRetention = 30 * 24 * time.Hour
)

// Purge 删除超过保留时间的任务。
func (j *Jobs) Purge(ctx context.Context) error {
	for status, retention := range map[JobStatus]time.Duration{JobDone: jobDoneRetention, JobFailed: jobFailedRetention} {
		before := jobTime(time.Now().Add(-retention))
		err := deleteInBatches(func() (int64, error) {
			return j.store.PurgeJobs(ctx, db.PurgeJobsParams{Status: string(status), FinishedAt: &before})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// deleteInBatches 反复执行有数量上限的删除，直到没有匹配的记录。
func deleteInBatches(remove func() (int64, error)) error {
	for {
		if n, err := remove(); err != nil || n == 0 {
			return err
		}
	}
}

// signaturePattern 匹配摘要（十六进制）和 Base64 编码的签名，后者包括转义斜杠和网址编码的写法。
var signaturePattern = func() *regexp.Regexp {
	const char = `(?:[0-9A-Za-z+/]|\\/|%2[BFbf])`
	return regexp.MustCompile(`[0-9A-Fa-f]{32,}|` + char + `{42,}(?:=|%3[Dd]){1,2}|` + char + `{64,}`)
}()

// hideSignatures 遮盖外部服务返回的文字中的签名。有些服务会把收到的请求原样写进错误说明。
func hideSignatures(s string) string { return signaturePattern.ReplaceAllString(s, "***") }

// oneLine 把控制字符和换行换成空格，截到最多 n 个字符。
func oneLine(s string, n int) string {
	return truncateRunes(strings.Join(strings.FieldsFunc(s, node.Unprintable), " "), n)
}

// truncateRunes 截到最多 n 个字符，并去掉无法存入数据库的字节。
func truncateRunes(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}
