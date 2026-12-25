// Package store 提供数据库连接、表结构迁移和事务。
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"

	"goboard/internal/store/db"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	*db.Queries
	DB *sql.DB

	mu sync.Mutex
	// 进行中的事务及其提交后要执行的函数
	hooks map[*db.Queries][]func()

	retries atomic.Int64
}

// Retries 返回启动以来因死锁、锁等待超时或 ErrRetry 重新执行事务的次数。
func (s *Store) Retries() int64 { return s.retries.Load() }

// Open 连接数据库并执行未应用的迁移。
func Open(ctx context.Context, cfg *mysql.Config, maxConns int) (*Store, error) {
	if err := Migrate(ctx, cfg); err != nil {
		return nil, fmt.Errorf("初始化数据库失败：%w", err)
	}
	return Connect(cfg, maxConns)
}

// Connect 连接数据库，不改动表结构。
func Connect(cfg *mysql.Config, maxConns int) (*Store, error) {
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return nil, err
	}
	conn := sql.OpenDB(connector)
	conn.SetMaxOpenConns(maxConns)
	conn.SetMaxIdleConns(maxConns)
	conn.SetConnMaxIdleTime(5 * time.Minute)
	conn.SetConnMaxLifetime(30 * time.Minute)

	return &Store{Queries: db.New(conn), DB: conn, hooks: map[*db.Queries][]func(){}}, nil
}

// Migrate 执行未应用的迁移。使用不限读写超时的独立连接，大表修改结构可能持续很久。
func Migrate(ctx context.Context, cfg *mysql.Config) error {
	cfg = cfg.Clone()
	cfg.ReadTimeout, cfg.WriteTimeout = 0, 0
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return err
	}
	conn := sql.OpenDB(connector)
	defer conn.Close()
	var version serverVersion
	if err := conn.QueryRowContext(ctx, "SELECT VERSION()").Scan(&version); err != nil {
		return err
	}
	if err := version.check(); err != nil {
		return err
	}
	provider, err := newProvider(conn)
	if err != nil {
		return err
	}
	versions, err := database.NewStore(goose.DialectMySQL, goose.DefaultTablename)
	if err != nil {
		return err
	}
	for {
		_, err := provider.UpByOne(ctx)
		if errors.Is(err, goose.ErrNoNextVersion) {
			return nil
		}
		var failed *goose.PartialError
		if errors.As(err, &failed) && alreadyApplied(failed) {
			err = versions.Insert(ctx, conn, database.InsertRequest{Version: failed.Failed.Source.Version})
		}
		if err != nil {
			return err
		}
	}
}

// serverVersion 是 SELECT VERSION() 的结果，如 8.0.36-0ubuntu0.22.04.1。
type serverVersion string

// check 要求 MySQL 8.0.19 以上。
func (v serverVersion) check() error {
	var major, minor, patch int
	_, err := fmt.Sscanf(string(v), "%d.%d.%d", &major, &minor, &patch)
	if err != nil || strings.Contains(string(v), "MariaDB") ||
		slices.Compare([]int{major, minor, patch}, []int{8, 0, 19}) < 0 {
		return fmt.Errorf("需要 MySQL 8.0.19 以上版本（不支持 MariaDB），当前版本是 %s", v)
	}
	return nil
}

// alreadyApplied 判断失败的迁移是否其实已经生效。MySQL 的 DDL 立即提交，在记录版本之前中断时，
// 重新执行会报对象已存在（或已不存在）。单条 DDL 是原子的，因此只有一条语句的迁移可以据此认定已完成。
func alreadyApplied(failed *goose.PartialError) bool {
	var e *mysql.MySQLError
	if !errors.As(failed.Err, &e) || !slices.Contains(appliedErrors, e.Number) {
		return false
	}
	b, err := migrations.ReadFile("migrations/" + path.Base(failed.Failed.Source.Path))
	return err == nil && upStatements(string(b)) == 1
}

// appliedErrors 依次为：表、列、索引、外键、检查约束已存在，要删除的表、列或约束不存在。
var appliedErrors = []uint16{1050, 1060, 1061, 1826, 3822, 1051, 1091}

// upStatements 返回迁移文件升级部分的语句数。
func upStatements(source string) int {
	up, _, _ := strings.Cut(source, "-- +goose Down")
	n := 0
	for line := range strings.Lines(up) {
		if strings.HasSuffix(strings.TrimSpace(line), ";") {
			n++
		}
	}
	return n
}

// newProvider 允许补上编号较小的迁移：各模块的迁移互相独立，合入顺序不一定与编号一致。
func newProvider(conn *sql.DB) (*goose.Provider, error) {
	dir, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	return goose.NewProvider(goose.DialectMySQL, conn, dir, goose.WithAllowOutofOrder(true))
}

// ErrRetry 使 Tx 回滚并重新执行，用于加锁后发现之前读到的内容已经过期。
var ErrRetry = errors.New("数据已变化，需要重试")

const (
	errDuplicate      = 1062
	errRowReferenced  = 1451
	errNoReferenced   = 1452
	errLockWait       = 1205
	errDeadlock       = 1213
	maxTxAttempts     = 6
	retryBackoffDelay = 50 * time.Millisecond
)

// Tx 在事务中执行 fn，遇到死锁、锁等待超时或 ErrRetry 会整体重试，因此 fn 不能有数据库以外的副作用。
func (s *Store) Tx(ctx context.Context, fn func(tx *sql.Tx, q *db.Queries) error) error {
	return s.tx(ctx, nil, fn)
}

// TxReadCommitted 与 Tx 相同，但每条语句读取最新提交的内容，加锁读取空范围时不锁间隙。
// 用于先查询有无记录、再插入的高并发事务，在默认隔离级别下它们会互相死锁。
func (s *Store) TxReadCommitted(ctx context.Context, fn func(tx *sql.Tx, q *db.Queries) error) error {
	return s.tx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted}, fn)
}

func (s *Store) tx(ctx context.Context, opts *sql.TxOptions, fn func(tx *sql.Tx, q *db.Queries) error) error {
	for attempt := 1; ; attempt++ {
		err := s.tryTx(ctx, opts, fn)
		if err == nil || attempt == maxTxAttempts || !(isMySQLError(err, errDeadlock) || isMySQLError(err, errLockWait) || errors.Is(err, ErrRetry)) {
			return err
		}
		s.retries.Add(1)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(rand.N(time.Duration(attempt) * retryBackoffDelay)):
		}
	}
}

func (s *Store) tryTx(ctx context.Context, opts *sql.TxOptions, fn func(tx *sql.Tx, q *db.Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	q := s.WithTx(tx)
	s.mu.Lock()
	s.hooks[q] = nil
	s.mu.Unlock()
	err = fn(tx, q)
	if err == nil {
		err = tx.Commit()
	}
	s.mu.Lock()
	hooks := s.hooks[q]
	delete(s.hooks, q)
	s.mu.Unlock()
	if err != nil {
		return err
	}
	for _, hook := range hooks {
		hook()
	}
	return nil
}

// AfterCommit 在 q 所属的事务提交后执行 fn，回滚时不执行；q 不在事务中时立即执行。
func (s *Store) AfterCommit(q *db.Queries, fn func()) {
	s.mu.Lock()
	hooks, inTx := s.hooks[q]
	if inTx {
		s.hooks[q] = append(hooks, fn)
	}
	s.mu.Unlock()
	if !inTx {
		fn()
	}
}

// IsDuplicate 表示违反唯一约束。
func IsDuplicate(err error) bool { return isMySQLError(err, errDuplicate) }

// IsReferenced 表示记录仍被其他表引用，不能删除。
func IsReferenced(err error) bool { return isMySQLError(err, errRowReferenced) }

// IsMissingReference 表示引用的记录不存在。
func IsMissingReference(err error) bool { return isMySQLError(err, errNoReferenced) }

func isMySQLError(err error, number uint16) bool {
	var e *mysql.MySQLError
	return errors.As(err, &e) && e.Number == number
}
