package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"

	"goboard/internal/config"
	"goboard/internal/legacy"
	"goboard/internal/service"
	"goboard/internal/store"
)

// maintenanceCommand 返回 args 对应的维护命令，不是维护命令或参数不正确时返回 nil。
func maintenanceCommand(args []string) func() error {
	if len(args) == 0 {
		return nil
	}
	flags := flag.NewFlagSet(args[0], flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var command func() error
	valid := func() bool { return true }
	switch args[0] {
	case "backup":
		command = runBackup
	case "clear-users":
		days := flags.Int("days", 30, "")
		confirmed := flags.Bool("yes", false, "")
		valid = func() bool { return *days >= 1 }
		command = func() error { return clearUsers(*days, *confirmed) }
	case "reset-subscriptions":
		after := flags.Int64("after", 0, "")
		valid = func() bool { return *after >= 0 }
		command = func() error { return resetSubscriptions(*after) }
	case "import":
		confirmed := flags.Bool("yes", false, "")
		command = func() error { return importLegacy(*confirmed) }
	default:
		return nil
	}
	if flags.Parse(args[1:]) != nil || flags.NArg() > 0 || !valid() {
		return nil
	}
	return command
}

func backupConfig(cfg *config.Config) service.BackupConfig {
	return service.BackupConfig{Dir: cfg.BackupDir, Program: cfg.MySQLDump, MySQL: cfg.MySQL}
}

func interruptible() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// runBackup 不执行迁移：升级前用新版本备份时，不能先改动表结构。
func runBackup() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := interruptible()
	defer stop()
	s, err := store.Connect(cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	settings, err := service.NewSettingsStore(ctx, s)
	if err != nil {
		return err
	}
	backups := service.NewBackups(settings)
	backups.Configure(backupConfig(cfg))
	if err := backups.CheckUser(os.Geteuid()); err != nil {
		return err
	}
	backup, err := backups.Create(ctx)
	if backup != nil {
		fmt.Printf("已保存到 %s（%d 字节）\n", backups.Path(backup.Name), backup.Size)
		if backup.Upload == service.UploadDone {
			fmt.Println("已上传到存储服务")
		}
	}
	return err
}

func withUsers(run func(ctx context.Context, users *service.Users) error) error {
	return withStore(func(ctx context.Context, s *store.Store) error { return run(ctx, service.NewUsers(s, nil)) })
}

func withStore(run func(ctx context.Context, s *store.Store) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	// 导入等大事务的提交和回滚可能超过一分钟，不限读写时间，需要时按 Ctrl+C 结束
	cfg.MySQL.ReadTimeout, cfg.MySQL.WriteTimeout = 0, 0
	ctx, stop := interruptible()
	defer stop()
	s, err := store.Open(ctx, cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	return run(ctx, s)
}

func clearUsers(days int, confirmed bool) error {
	return withUsers(func(ctx context.Context, users *service.Users) error {
		ids, examples, err := users.Idle(ctx, days)
		if err != nil {
			return err
		}
		fmt.Printf("注册超过 %d 天、从未登录，且没有套餐、流量、余额、订单和其他记录的用户有 %d 个\n", days, len(ids))
		if len(ids) == 0 {
			return nil
		}
		fmt.Println("例如：" + strings.Join(examples, "、"))
		if !confirmed {
			if err := confirm(ctx, os.Stdin, "删除后无法恢复", len(ids)); err != nil {
				return err
			}
		}
		deleted, err := users.DeleteIdle(ctx, days, ids)
		fmt.Printf("已删除 %d 个用户\n", deleted)
		return err
	})
}

func resetSubscriptions(after int64) error {
	return withUsers(func(ctx context.Context, users *service.Users) error {
		ids, err := users.After(ctx, after)
		if err != nil {
			return err
		}
		if after == 0 {
			fmt.Printf("将更换全部 %d 个用户的订阅地址和 UUID\n", len(ids))
		} else {
			fmt.Printf("将更换 ID 大于 %d 的 %d 个用户的订阅地址和 UUID\n", after, len(ids))
		}
		if len(ids) == 0 {
			return nil
		}
		if err := confirm(ctx, os.Stdin, "现有的订阅地址和连接将全部失效，用户需要重新导入订阅", len(ids)); err != nil {
			return err
		}
		done, err := users.ResetCredentials(ctx, ids)
		fmt.Printf("已更换 %d 个用户\n", done)
		if err != nil && done > 0 {
			fmt.Printf("没有全部完成。只更换剩余的用户：goboard reset-subscriptions --after %d\n不加 --after 时，已更换的用户会再次更换\n", ids[done-1])
		}
		return err
	})
}

// importLegacy 从 Xboard 或 v2board 导入数据，confirmed 为假时只检查。连接串含有密码，因此从环境变量读取。
func importLegacy(confirmed bool) error {
	from := os.Getenv("GOBOARD_IMPORT_FROM")
	if from == "" {
		return errors.New("请用环境变量 GOBOARD_IMPORT_FROM 指定旧面板的 MySQL 连接串或 SQLite 文件")
	}
	return withStore(func(ctx context.Context, s *store.Store) error {
		settings, err := service.NewSettingsStore(ctx, s)
		if err != nil {
			return err
		}
		source, err := legacy.Open(ctx, from)
		if err != nil {
			return err
		}
		defer source.Close()
		report, err := service.NewImporter(s, settings).Run(ctx, source, confirmed)
		if err != nil {
			return err
		}
		for _, c := range report.Counts {
			fmt.Printf("%s：共 %d，导入 %d\n", c.Name, c.Read, c.Imported)
		}
		if len(report.Notes) > 0 {
			fmt.Println("\n需要注意：")
		}
		for _, n := range report.Notes {
			fmt.Printf("- %s：%d 个，如%s\n", n.Text, n.Count, strings.Join(n.Examples, "、"))
		}
		fmt.Println("\n不会导入：路由规则、节点证书、支付方式、系统设置、礼品卡、流量统计")
		if confirmed {
			fmt.Println("\n导入完成，请启动面板")
		} else {
			fmt.Println("\n以上是检查结果，没有写入数据。确认后加上 --yes 导入")
		}
		return nil
	})
}

// confirm 要求输入用户数确认，避免误操作。ctx 结束时立即返回，不等待输入。
func confirm(ctx context.Context, in io.Reader, warning string, count int) error {
	fmt.Printf("%s。输入用户数 %d 确认：", warning, count)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(in).ReadString('\n')
		answer <- line
	}()
	select {
	case <-ctx.Done():
	case line := <-answer:
		if strings.TrimSpace(line) == strconv.Itoa(count) {
			return nil
		}
		if strings.HasSuffix(line, "\n") {
			return errCanceled
		}
	}
	fmt.Println()
	return errCanceled
}

var errCanceled = errors.New("已取消")
