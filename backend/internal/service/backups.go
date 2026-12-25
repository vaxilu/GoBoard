package service

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-sql-driver/mysql"

	"goboard/internal/httpx"
	"goboard/internal/publicnet"
)

// Backups 用 mysqldump 备份数据库。每个备份在备份目录中有一个数据文件和一个同名的 .json 记录，
// 记录不存数据库：恢复旧备份后，列表仍与目录中的文件一致，数据库故障时也能写入。
type Backups struct {
	settings *SettingsStore
	config   BackupConfig

	// queue 中是已取得的目录锁的释放函数，持有锁才能加入，因此最多一个
	queue chan func()
	// running 是本进程正在执行的备份的开始时间
	running atomic.Pointer[time.Time]
	// attempted 是最近一次开始的时间，磁盘写满时可能没有留下记录
	attempted atomic.Pointer[time.Time]

	// reserve 是备份期间磁盘至少保留的空间，数据库可能在同一磁盘上
	reserve   uint64
	transport http.RoundTripper
}

// BackupConfig 来自环境变量。
type BackupConfig struct {
	// Dir 为空表示没有启用备份
	Dir string
	// Program 是 mysqldump 的路径或名称
	Program string
	MySQL   *mysql.Config
}

const (
	backupTimeout = 6 * time.Hour
	backupReserve = 512 << 20
	// maxBackupDelay 是自动备份因目录被其他进程锁定而推迟的正常时间
	maxBackupDelay = time.Hour
	// backupSpaceCheck 是每写入多少字节检查一次剩余空间
	backupSpaceCheck = 16 << 20
	partialSuffix    = ".partial"
	// maxFailedBackups 是保留的失败记录数
	maxFailedBackups = 20
	maxBackupDetail  = 500
)

// BackupFailure 是备份失败的原因。
type BackupFailure string

const (
	BackupNoProgram   BackupFailure = "no_program"
	BackupDiskFull    BackupFailure = "disk_full"
	BackupInterrupted BackupFailure = "interrupted"
	BackupDumpFailed  BackupFailure = "dump_failed"
	// BackupMissing 表示数据文件已被手动删除，不写入记录
	BackupMissing BackupFailure = "missing"
	// BackupUnrecorded 表示有数据文件而没有有效的记录，不能确定是否完整，不写入记录
	BackupUnrecorded BackupFailure = "unrecorded"
)

// BackupUpload 是上传到对象存储的状态。
type BackupUpload string

const (
	UploadNone    BackupUpload = "none"
	UploadRunning BackupUpload = "running"
	UploadDone    BackupUpload = "done"
	UploadFailed  BackupUpload = "failed"
)

// Backup 是一次备份的记录。
type Backup struct {
	Name       string    `json:"-"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	Size       int64     `json:"size"`
	// Failure 为空表示成功
	Failure BackupFailure `json:"failure,omitempty"`
	// Detail 是程序或存储服务给出的错误信息
	Detail string       `json:"detail,omitempty"`
	Upload BackupUpload `json:"upload"`
}

type backupError struct {
	failure BackupFailure
	detail  string
}

func (e *backupError) Error() string {
	var text string
	switch e.failure {
	case BackupNoProgram:
		text = "找不到 mysqldump"
	case BackupDiskFull:
		text = "磁盘空间不足"
	case BackupInterrupted:
		text = "备份被中断"
	case BackupDumpFailed:
		text = "导出数据库失败"
	case BackupMissing:
		text = "备份文件已不存在"
	case BackupUnrecorded:
		text = "备份记录已丢失"
	}
	if e.detail == "" {
		return text
	}
	return text + "：" + e.detail
}

var (
	errBackupUnavailable = httpx.New(http.StatusServiceUnavailable, "backup_unavailable", "没有设置备份目录，请在服务器上设置环境变量 GOBOARD_BACKUP_DIR")
	errBackupDir         = httpx.New(http.StatusServiceUnavailable, "backup_unavailable", "无法读写备份目录，请检查目录的权限")
	errBackupRunning     = httpx.Conflict("正在备份，请稍后再试")
)

func NewBackups(settings *SettingsStore) *Backups {
	return &Backups{settings: settings, queue: make(chan func(), 1), reserve: backupReserve, transport: publicnet.NewTransport()}
}

// Configure 设置备份目录和数据库连接，必须在使用前调用；没有调用时备份不可用。
func (b *Backups) Configure(config BackupConfig) { b.config = config }

// Available 表示是否设置了备份目录。
func (b *Backups) Available() bool { return b.config.Dir != "" }

// Running 返回正在执行的备份的开始时间，没有时为 nil。
func (b *Backups) Running() *time.Time { return b.running.Load() }

// acquire 锁定备份目录，命令行与服务同时备份时后者失败。进程退出时系统自动释放。
func (b *Backups) acquire() (release func(), err error) {
	if !b.Available() {
		return nil, errBackupUnavailable
	}
	lock, err := b.openLock()
	if err != nil {
		slog.Error("无法写入备份目录", "err", err)
		return nil, errBackupDir
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errBackupRunning
		}
		return nil, err
	}
	return func() { b.unlock(lock) }, nil
}

// unlock 先解锁再关闭：正在启动的子进程会短暂持有同一个文件，只关闭不能立即解锁。
func (*Backups) unlock(lock *os.File) {
	_ = syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	lock.Close()
}

// CheckUser 防止用 root 执行时生成服务读写不了的文件。其他用户能否读写由系统判断。
func (b *Backups) CheckUser(euid int) error {
	if !b.Available() {
		return errBackupUnavailable
	}
	if euid != 0 {
		return nil
	}
	var found [2]*syscall.Stat_t
	for i, path := range []string{b.config.Dir, b.lockPath()} {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		found[i] = info.Sys().(*syscall.Stat_t)
	}
	return b.checkRoot(found[0], found[1])
}

// checkRoot 判断 root 能否在备份目录中创建文件，dir、lock 不存在时为 nil。
// 锁文件在服务启动时创建，它的属主就是运行服务的用户；还没有锁文件时按目录判断。
func (*Backups) checkRoot(dir, lock *syscall.Stat_t) error {
	owner := cmp.Or(lock, dir)
	if owner == nil || lock == nil && dir.Uid == 0 && dir.Mode&0o022 != 0 {
		return errors.New("无法确定运行服务的用户，请先启动一次服务，再用 root 备份")
	}
	if owner.Uid == 0 {
		return nil
	}
	name := strconv.FormatUint(uint64(owner.Uid), 10)
	if u, err := user.LookupId(name); err == nil {
		name = u.Username
	}
	return fmt.Errorf("备份目录由用户 %s 使用，请用该用户执行", name)
}

func (b *Backups) lockPath() string { return filepath.Join(b.config.Dir, ".lock") }

func (b *Backups) openLock() (*os.File, error) {
	if err := os.MkdirAll(b.config.Dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(b.lockPath(), os.O_CREATE|os.O_RDWR, 0o600)
}

// Start 在后台开始一次备份，由 Run 执行。
func (b *Backups) Start() error {
	release, err := b.acquire()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	b.running.Store(&now)
	b.queue <- release
	return nil
}

// Recover 清理上次退出时中断的备份。清理会占用目录，必须在周期任务启动之前完成。
func (b *Backups) Recover() {
	if !b.Available() {
		return
	}
	// 另一个进程正在备份时由它清理
	if release, err := b.acquire(); err == nil {
		b.sweep()
		release()
	}
}

// Run 执行 Start 提交的备份，ctx 结束后中断执行中的备份再返回。
func (b *Backups) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case release := <-b.queue:
			b.runOne(ctx, release)
		}
	}
}

func (b *Backups) runOne(ctx context.Context, release func()) {
	defer release()
	defer b.running.Store(nil)
	defer func() {
		if v := recover(); v != nil {
			slog.Error("备份崩溃", "panic", v, "stack", string(debug.Stack()))
		}
	}()
	// 失败原因已写入记录和日志
	_, _ = b.create(ctx)
}

// RunDue 到了设置的时间时开始备份。错过的在下次启动后补上，失败的等到第二天。
func (b *Backups) RunDue(now time.Time) error {
	settings := b.settings.Get().Backup
	if !settings.Enabled || !b.Available() {
		return nil
	}
	due := settings.lastDue(now)
	if at := b.attempted.Load(); at != nil && !at.Before(due) && !at.After(now) {
		return nil
	}
	records, err := b.known(now)
	if err != nil {
		return err
	}
	if len(records) > 0 && !records[0].StartedAt.Before(due) {
		return nil
	}
	// 其他备份正在执行时稍后再试；目录一直被别的进程锁定时报告，服务自己的备份不算
	err = b.Start()
	if errors.Is(err, errBackupRunning) && (b.Running() != nil || now.Sub(due) < maxBackupDelay) {
		return nil
	}
	return err
}

// Create 立即备份，完成后返回。上传失败时同时返回记录和错误，本地文件仍然可用。
func (b *Backups) Create(ctx context.Context) (*Backup, error) {
	release, err := b.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	return b.create(ctx)
}

// Path 返回备份文件的路径。
func (b *Backups) Path(name string) string { return filepath.Join(b.config.Dir, name) }

func (b *Backups) create(ctx context.Context) (*Backup, error) {
	ctx, cancel := context.WithTimeout(ctx, backupTimeout)
	defer cancel()
	b.sweep()
	settings := b.settings.Get().Backup
	started := time.Now().UTC()
	b.attempted.Store(&started)
	record := &Backup{
		Name:      fmt.Sprintf("goboard-%s-%s.sql.gz", started.Format("20060102T150405Z"), strings.ToLower(rand.Text()[:6])),
		StartedAt: started, Upload: UploadNone,
	}
	partial := b.Path(record.Name) + partialSuffix
	size, err := b.dump(ctx, partial)
	record.Size, record.FinishedAt = size, time.Now().UTC()
	if err != nil {
		slog.Error("备份失败", "err", err)
		b.fail(record, err)
		return nil, err
	}
	if settings.UploadEnabled {
		record.Upload = UploadRunning
	}
	// 先写记录：在两步之间中断时，残留的临时文件会被清理，不会留下没有记录的文件
	if err = b.save(record); err == nil {
		err = os.Rename(partial, b.Path(record.Name))
	}
	if err != nil {
		slog.Error("保存备份失败", "err", err)
		_ = os.Remove(partial)
		return nil, err
	}
	slog.Info("备份完成", "file", record.Name, "bytes", record.Size, "took", record.FinishedAt.Sub(started).Round(time.Millisecond))

	if settings.UploadEnabled {
		if err = b.upload(ctx, settings, record.Name); err != nil {
			// 签名由密钥算出，密钥本身没有发给存储服务
			slog.Error("上传备份失败，本地文件已保留", "file", record.Name, "err", oneLine(hideSignatures(err.Error()), maxBackupDetail))
			record.Upload, record.Detail = UploadFailed, oneLine(hideSignatures(b.uploadDetail(err)), maxBackupDetail)
			err = errors.New("备份已完成，但上传失败：" + record.Detail)
		} else {
			record.Upload = UploadDone
		}
		if err := b.save(record); err != nil {
			slog.Error("保存备份记录失败", "file", record.Name, "err", err)
		}
	}
	b.prune(int(settings.Keep))
	return record, err
}

// fail 保存失败的记录。磁盘写满时可能写不进去，此时只有日志。
func (b *Backups) fail(record *Backup, cause error) {
	record.Failure, record.Detail = BackupDumpFailed, ""
	if e, ok := errors.AsType[*backupError](cause); ok {
		record.Failure, record.Detail = e.failure, e.detail
	}
	record.Size = 0
	if err := b.save(record); err != nil {
		slog.Error("保存备份记录失败", "file", record.Name, "err", err)
	}
	b.prune(int(b.settings.Get().Backup.Keep))
}

// dump 把数据库导出并压缩到 path，失败时删除。返回文件大小。
func (b *Backups) dump(ctx context.Context, path string) (size int64, err error) {
	program, err := exec.LookPath(b.config.Program)
	if err != nil {
		return 0, &backupError{BackupNoProgram, b.config.Program}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		file.Close()
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	options, err := b.options()
	if err != nil {
		return 0, err
	}
	defer options.Close()

	out := &spaceWriter{file: file, reserve: b.reserve}
	compressed := gzip.NewWriter(out)
	var tail tailWriter
	var stderr bytes.Buffer
	// single-transaction 读取同一时刻的数据，不锁表
	cmd := exec.CommandContext(ctx, program, "--defaults-file=/dev/fd/3", "--single-transaction", "--quick", "--hex-blob",
		"--no-tablespaces", "--set-gtid-purged=OFF", "--default-character-set=utf8mb4", b.config.MySQL.DBName)
	cmd.ExtraFiles = []*os.File{options}
	cmd.Stdout, cmd.Stderr = io.MultiWriter(compressed, &tail), &stderr
	// 不传入本程序的环境变量，其中有密钥
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.WaitDelay = 10 * time.Second
	err = cmd.Run()
	if err == nil {
		err = firstError(compressed.Close(), file.Sync())
	}
	// 写入失败时 mysqldump 随之退出，原因以写入的错误为准
	switch {
	case out.err != nil:
		return 0, out.err
	case ctx.Err() != nil:
		return 0, &backupError{failure: BackupInterrupted}
	case err != nil:
		detail := cmp.Or(strings.TrimSpace(stderr.String()), err.Error())
		return 0, &backupError{BackupDumpFailed, truncateRunes(detail, maxBackupDetail)}
	case !tail.completed():
		return 0, &backupError{BackupDumpFailed, "导出的内容不完整"}
	}
	return out.size, nil
}

// options 返回 mysqldump 的选项文件。通过管道传递，密码不出现在命令行、环境变量和磁盘上。
func (b *Backups) options() (*os.File, error) {
	c := b.config.MySQL
	lines := []string{"[client]", "user=" + b.optionValue(c.User), "password=" + b.optionValue(c.Passwd), "get-server-public-key"}
	if c.Net == "unix" {
		lines = append(lines, "protocol=socket", "socket="+b.optionValue(c.Addr))
	} else {
		at := strings.LastIndexByte(c.Addr, ':')
		if at < 0 {
			return nil, fmt.Errorf("数据库地址不正确：%s", c.Addr)
		}
		lines = append(lines, "protocol=tcp", "host="+b.optionValue(strings.Trim(c.Addr[:at], "[]")), "port="+c.Addr[at+1:])
	}
	switch c.TLSConfig {
	case "", "false", "preferred":
	case "skip-verify":
		lines = append(lines, "ssl-mode=REQUIRED")
	default:
		lines = append(lines, "ssl-mode=VERIFY_IDENTITY")
		// mysqldump 不使用系统信任的证书，需要指定文件
		for _, path := range []string{os.Getenv("SSL_CERT_FILE"), "/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt", "/etc/ssl/cert.pem"} {
			if _, err := os.Stat(path); err == nil {
				lines = append(lines, "ssl-ca="+b.optionValue(path))
				break
			}
		}
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer w.Close()
	// 内容远小于管道的缓冲区，不会阻塞
	if _, err := io.WriteString(w, strings.Join(lines, "\n")+"\n"); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

// optionValue 按 MySQL 选项文件的规则加引号并转义。
func (*Backups) optionValue(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s) + `"`
}

// tailWriter 保留最后写入的内容，用来确认 mysqldump 已完整导出，它在末尾写入一行结束标记。
type tailWriter struct{ tail []byte }

func (w *tailWriter) Write(p []byte) (int, error) {
	const size = 256
	w.tail = append(w.tail, p[max(len(p)-size, 0):]...)
	w.tail = append(w.tail[:0], w.tail[max(len(w.tail)-size, 0):]...)
	return len(p), nil
}

func (w *tailWriter) completed() bool {
	text := bytes.TrimSpace(w.tail)
	return bytes.HasPrefix(text[bytes.LastIndexByte(text, '\n')+1:], []byte("-- Dump completed"))
}

// spaceWriter 在磁盘剩余空间低于 reserve 时停止写入。
type spaceWriter struct {
	file      *os.File
	reserve   uint64
	size      int64
	nextCheck int64
	err       error
}

func (w *spaceWriter) Write(p []byte) (int, error) {
	if w.size >= w.nextCheck {
		w.nextCheck = w.size + backupSpaceCheck
		if space, err := diskSpace(w.file.Name()); err == nil && space.Available < w.reserve {
			w.err = &backupError{failure: BackupDiskFull}
		}
	}
	if w.err != nil {
		return 0, w.err
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) {
		err = &backupError{failure: BackupDiskFull}
	}
	w.err = err
	return n, err
}

// Space 是磁盘或内存的容量，单位字节。
type Space struct {
	Total     uint64
	Available uint64
}

func diskSpace(path string) (*Space, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return nil, err
	}
	block := uint64(s.Bsize)
	return &Space{Total: s.Blocks * block, Available: s.Bavail * block}, nil
}

// backupName 是备份文件的命名规则，不符合的文件与备份无关，不显示也不删除。
var backupName = regexp.MustCompile(`^goboard-\d{8}T\d{6}Z-[a-z0-9]{6}\.sql\.gz$`)

const recordSuffix = ".json"

func (b *Backups) save(record *Backup) error {
	content, err := json.Marshal(record)
	if err != nil {
		return err
	}
	path := b.Path(record.Name) + recordSuffix
	file, err := os.OpenFile(path+partialSuffix, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	// 先写入磁盘再改名，断电后不会留下空的记录
	_, err = file.Write(content)
	if err = firstError(err, file.Sync(), file.Close()); err != nil {
		_ = os.Remove(path + partialSuffix)
		return err
	}
	return os.Rename(path+partialSuffix, path)
}

// startedAt 从文件名得出开始时间。
func (*Backups) startedAt(name string) time.Time {
	at, _ := time.Parse("20060102T150405Z", name[len("goboard-"):len("goboard-20060102T150405Z")])
	return at
}

// load 读取备份的记录，没有记录和数据文件时返回 nil。
func (b *Backups) load(name string) *Backup {
	file, fileErr := os.Stat(b.Path(name))
	record := &Backup{Name: name}
	content, err := os.ReadFile(b.Path(name) + recordSuffix)
	if err == nil {
		err = json.Unmarshal(content, record)
	}
	if err == nil && !record.StartedAt.IsZero() {
		if record.Failure == "" && errors.Is(fileErr, os.ErrNotExist) {
			record.Failure = BackupMissing
		}
		return record
	}
	if fileErr != nil {
		return nil
	}
	return &Backup{Name: name, StartedAt: b.startedAt(name), FinishedAt: file.ModTime().UTC(), Size: file.Size(), Failure: BackupUnrecorded, Upload: UploadNone}
}

// List 返回全部备份，新的在前。
func (b *Backups) List() ([]*Backup, error) {
	entries, err := b.entries()
	if err != nil {
		slog.Error("无法读取备份目录", "err", err)
		return nil, errBackupDir
	}
	names := map[string]bool{}
	for _, entry := range entries {
		if name := strings.TrimSuffix(entry.Name(), recordSuffix); backupName.MatchString(name) {
			names[name] = true
		}
	}
	records := []*Backup{}
	for name := range names {
		if record := b.load(name); record != nil {
			records = append(records, record)
		}
	}
	slices.SortFunc(records, func(a, b *Backup) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), strings.Compare(b.Name, a.Name))
	})
	return records, nil
}

// known 返回有有效记录的备份，新的在前。开始时间晚于 now 的是服务器时间曾经不正确时留下的，不能作为判断依据。
func (b *Backups) known(now time.Time) ([]*Backup, error) {
	records, err := b.List()
	return slices.DeleteFunc(records, func(r *Backup) bool {
		return r.Failure == BackupUnrecorded || r.StartedAt.After(now)
	}), err
}

// entries 列出备份目录，尚未创建时为空。
func (b *Backups) entries() ([]os.DirEntry, error) {
	if !b.Available() {
		return nil, nil
	}
	entries, err := os.ReadDir(b.config.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return entries, err
}

// Delete 删除备份文件及其记录，已上传的副本不受影响。
func (b *Backups) Delete(name string) error {
	if !backupName.MatchString(name) {
		return httpx.ErrNotFound
	}
	release, err := b.acquire()
	if err != nil {
		return err
	}
	defer release()
	if b.load(name) == nil {
		return httpx.ErrNotFound
	}
	return b.remove(name)
}

func (b *Backups) remove(name string) error {
	for _, path := range []string{b.Path(name), b.Path(name) + recordSuffix} {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// sweep 清理中断的备份留下的临时文件，并把中断的备份和上传记为失败。调用时必须持有锁。
func (b *Backups) sweep() {
	records, err := b.List()
	if err != nil {
		slog.Error("读取备份记录失败", "err", err)
		return
	}
	for _, record := range records {
		if record.Upload == UploadRunning {
			record.Upload = UploadFailed
			if err := b.save(record); err != nil {
				slog.Error("保存备份记录失败", "file", record.Name, "err", err)
			}
		}
	}
	entries, err := b.entries()
	if err != nil {
		slog.Error("读取备份目录失败", "err", err)
		return
	}
	for _, entry := range entries {
		name, ok := strings.CutSuffix(entry.Name(), partialSuffix)
		if !ok || !backupName.MatchString(strings.TrimSuffix(name, recordSuffix)) {
			continue
		}
		info, err := entry.Info()
		if err == nil && backupName.MatchString(name) {
			b.fail(&Backup{Name: name, StartedAt: b.startedAt(name), FinishedAt: info.ModTime().UTC(), Upload: UploadNone}, &backupError{failure: BackupInterrupted})
		}
		if err := os.Remove(b.Path(entry.Name())); err != nil {
			slog.Error("清理未完成的备份失败", "file", entry.Name(), "err", err)
		}
	}
}

// prune 只保留最近 keep 份可用的备份，以及最近的失败记录。没有有效记录的文件不清理。
func (b *Backups) prune(keep int) {
	records, err := b.known(time.Now())
	if err != nil {
		slog.Error("清理旧备份失败", "err", err)
		return
	}
	kept, failed := 0, 0
	for _, record := range records {
		count, limit := &kept, keep
		if record.Failure != "" {
			count, limit = &failed, maxFailedBackups
		}
		if *count++; *count <= limit {
			continue
		}
		if err := b.remove(record.Name); err != nil {
			slog.Error("清理旧备份失败", "file", record.Name, "err", err)
		}
	}
}
