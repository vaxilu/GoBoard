package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"goboard/internal/api"
	"goboard/internal/config"
	"goboard/internal/httpx"
	"goboard/internal/store"
)

// Version 是发布的版本，编译时写入
var Version = "dev"

const usage = `用法：
  goboard                         启动服务
  goboard create-admin <邮箱>     创建管理员，或重置已有账号的密码并设为管理员
  goboard backup                  立即备份数据库
  goboard clear-users [--days 30] [--yes]
                                  删除注册超过指定天数、从未登录，且没有套餐、流量、余额、订单和其他记录的用户，--yes 跳过确认
  goboard reset-subscriptions [--after ID]
                                  更换全部用户的订阅地址和 UUID，--after 只处理 ID 更大的用户，用于中断后继续
  goboard import [--yes]          从 Xboard 或 v2board 导入数据，不加 --yes 时只检查。
                                  用环境变量 GOBOARD_IMPORT_FROM 指定旧面板的 MySQL 连接串或 SQLite 文件
  goboard admin-path              查看后台路径
  goboard reset-admin-path        重新生成后台路径，并取消后台域名和“只允许通过用户端网址访问”
  goboard version                 查看版本`

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("服务异常退出", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "version" {
		fmt.Println(Version)
		return nil
	}
	if command := maintenanceCommand(args); command != nil {
		if err := command(); err != nil {
			fmt.Fprintln(os.Stderr, httpx.Text(err))
			os.Exit(1)
		}
		return nil
	}
	command := strings.Join(args[:min(len(args), 1)], "")
	arity, known := map[string]int{"": 0, "create-admin": 2, "admin-path": 1, "reset-admin-path": 1}[command]
	if !known || len(args) != arity {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := store.Open(ctx, cfg.MySQL, cfg.MaxDBConns)
	if err != nil {
		return err
	}
	defer s.DB.Close()
	app, err := api.New(ctx, s, cfg.JWTSecret, cfg.TrustedProxies)
	if err != nil {
		return err
	}

	switch command {
	case "create-admin":
		password, err := app.Accounts.CreateAdmin(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Println("密码：" + password)
		return nil
	case "admin-path":
		if path := app.Settings.Get().Safe.AdminPath; path != "" {
			fmt.Println("/" + path + "/")
			if host := app.Settings.Get().Safe.AdminHost; host != "" {
				fmt.Println("只能通过后台域名打开：" + host)
			}
		} else {
			fmt.Println("还没有后台路径，设置 GOBOARD_WEB_DIR 后启动服务时生成")
		}
		return nil
	case "reset-admin-path":
		if err := app.Settings.ResetAdminAccess(ctx); err != nil {
			return err
		}
		fmt.Println("/" + app.Settings.Get().Safe.AdminPath + "/")
		fmt.Println("重启服务后生效")
		return nil
	}

	if cfg.WebDir != "" {
		if err := app.ServePages(ctx, cfg.WebDir); err != nil {
			return err
		}
	}
	app.Backups.Configure(backupConfig(cfg))
	app.TrafficQueue.Configure(cfg.AMQPURL, "goboard.traffic")
	return serve(ctx, cfg.Listen, app)
}

func serve(ctx context.Context, listen string, app *api.App) error {
	srv := &http.Server{
		Addr:              listen,
		Handler:           app.Handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}

	var background sync.WaitGroup
	defer background.Wait()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	background.Go(func() { app.Run(ctx) })

	failed := make(chan error, 1)
	go func() {
		slog.Info("服务已启动", "version", Version, "listen", listen)
		failed <- srv.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	return srv.Shutdown(shutdownCtx)
}
