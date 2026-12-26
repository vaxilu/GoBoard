package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/joho/godotenv"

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
  goboard import [--from 旧面板的数据库] [--yes]
                                  从 Xboard 或 v2board 导入数据，先显示检查结果，确认后导入。
                                  --from 是 SQLite 文件或 MySQL 连接串，不指定时逐项询问；--yes 跳过检查和确认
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
	if len(args) > 0 {
		if err := loadInstalledConfig(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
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
	app.System.Version = Version
	app.Backups.Configure(backupConfig(cfg))
	app.TrafficQueue.Configure(cfg.AMQPURL, "goboard.traffic")
	return serve(ctx, cfg.Listen, app)
}

// installedConfig 是安装脚本写入的配置，服务由 systemd 读取它。
const installedConfig = "/etc/goboard/goboard.env"

// loadInstalledConfig 使命令可以直接执行，不用先读取配置。已设置环境变量或没有该文件时不处理。
func loadInstalledConfig() error {
	if os.Getenv("GOBOARD_DSN") != "" {
		return nil
	}
	if err := godotenv.Load(installedConfig); err != nil && !errors.Is(err, fs.ErrNotExist) {
		if errors.Is(err, fs.ErrPermission) {
			return errors.New("没有权限读取 " + installedConfig + "，请用 root 执行")
		}
		// 解析错误中可能含有密码，不显示
		return errors.New(installedConfig + " 的格式不正确")
	}
	return nil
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
