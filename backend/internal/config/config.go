// Package config 从环境变量读取启动配置。
package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	amqp "github.com/rabbitmq/amqp091-go"
)

type Config struct {
	Listen         string
	JWTSecret      []byte
	MySQL          *mysql.Config
	MaxDBConns     int
	TrustedProxies []string
	// AMQPURL 是 RabbitMQ 的地址，含密码，不能写入日志；为空时流量直接写入数据库
	AMQPURL string
	// BackupDir 是数据库备份的目录，为空时不能备份
	BackupDir string
	// MySQLDump 是 mysqldump 的路径或名称
	MySQLDump string
	// WebDir 是两端构建产物所在的目录，为空时页面由其他程序提供
	WebDir string
}

func Load() (*Config, error) {
	c := &Config{
		Listen:    cmp.Or(os.Getenv("GOBOARD_LISTEN"), "127.0.0.1:8080"),
		JWTSecret: []byte(os.Getenv("GOBOARD_JWT_SECRET")),
		BackupDir: os.Getenv("GOBOARD_BACKUP_DIR"),
		MySQLDump: cmp.Or(os.Getenv("GOBOARD_MYSQLDUMP"), "mysqldump"),
		WebDir:    os.Getenv("GOBOARD_WEB_DIR"),
		AMQPURL:   os.Getenv("GOBOARD_AMQP_URL"),
	}
	// HS256 的密钥短于哈希输出长度（32 字节）时可被离线暴力破解
	if len(c.JWTSecret) < 32 {
		return nil, errors.New("GOBOARD_JWT_SECRET 至少需要 32 字节")
	}

	var err error
	if c.MySQL, err = ParseDSN(os.Getenv("GOBOARD_DSN")); err != nil {
		return nil, fmt.Errorf("GOBOARD_DSN 不正确：%w", err)
	}
	c.MaxDBConns, err = strconv.Atoi(cmp.Or(os.Getenv("GOBOARD_DB_MAX_CONNS"), "20"))
	if err != nil || c.MaxDBConns < 2 {
		return nil, errors.New("GOBOARD_DB_MAX_CONNS 应为不小于 2 的整数")
	}
	if c.AMQPURL != "" {
		// 解析错误中含有完整的地址，不能返回
		if _, err := amqp.ParseURI(c.AMQPURL); err != nil {
			return nil, errors.New("GOBOARD_AMQP_URL 不正确，格式为 amqp://用户名:密码@地址:5672/，特殊字符需要转义")
		}
	}
	for p := range strings.SplitSeq(cmp.Or(os.Getenv("GOBOARD_TRUSTED_PROXIES"), "127.0.0.1,::1"), ",") {
		c.TrustedProxies = append(c.TrustedProxies, strings.TrimSpace(p))
	}
	if err := c.checkBackupDir(); err != nil {
		return nil, err
	}
	return c, nil
}

// checkBackupDir 防止备份被网页访问：备份目录与网页目录不能互相包含。
func (c *Config) checkBackupDir() error {
	if c.BackupDir == "" || c.WebDir == "" {
		return nil
	}
	// 两端的目录可能是指向别处的符号链接
	for _, web := range []string{c.WebDir, filepath.Join(c.WebDir, "user"), filepath.Join(c.WebDir, "admin")} {
		for _, pair := range [][2]string{{web, c.BackupDir}, {c.BackupDir, web}} {
			inside, err := contains(pair[0], pair[1])
			if err != nil {
				return fmt.Errorf("检查 GOBOARD_BACKUP_DIR 与 GOBOARD_WEB_DIR 失败：%w", err)
			}
			if inside {
				return errors.New("GOBOARD_BACKUP_DIR 与 GOBOARD_WEB_DIR 不能互相包含，否则备份可能被公开访问")
			}
		}
	}
	return nil
}

// contains 判断 path 是否为 dir 或在其中。逐级比较是否为同一个目录，不受符号链接和大小写影响；
// path 还不存在的部分按已存在的上级判断，dir 不存在时为 false。
func contains(dir, path string) (bool, error) {
	target, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if path, err = filepath.Abs(path); err != nil {
		return false, err
	}
	real, err := filepath.EvalSymlinks(path)
	for errors.Is(err, fs.ErrNotExist) && path != filepath.Dir(path) {
		path = filepath.Dir(path)
		real, err = filepath.EvalSymlinks(path)
	}
	for ; err == nil; real = filepath.Dir(real) {
		var info fs.FileInfo
		if info, err = os.Stat(real); err != nil {
			break
		}
		if os.SameFile(info, target) {
			return true, nil
		}
		if real == filepath.Dir(real) {
			return false, nil
		}
	}
	return false, err
}

// ParseDSN 解析连接串，并固定业务代码依赖的连接参数。
func ParseDSN(dsn string) (*mysql.Config, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.DBName == "" {
		return nil, errors.New("缺少数据库名")
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	// 影响行数按匹配到的行计算，提交相同内容的修改不会被误判为记录不存在
	cfg.ClientFoundRows = true
	// 在客户端拼接参数，省去每条语句的预处理往返
	cfg.InterpolateParams = true
	cfg.MultiStatements = false
	cfg.Timeout = cmp.Or(cfg.Timeout, 5*time.Second)
	cfg.ReadTimeout = cmp.Or(cfg.ReadTimeout, time.Minute)
	cfg.WriteTimeout = cmp.Or(cfg.WriteTimeout, time.Minute)
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	return cfg, nil
}
