package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strings"

	"github.com/go-sql-driver/mysql"
	"golang.org/x/term"

	"goboard/internal/legacy"
	"goboard/internal/service"
	"goboard/internal/store"
)

// legacyImport 是一次导入，from 是旧面板的 SQLite 文件或 MySQL 连接串。
type legacyImport struct {
	from     string
	importer *service.Importer
}

// importLegacy 从 Xboard 或 v2board 导入数据。from 为空时询问，confirmed 为假时先检查，确认后再导入。
func importLegacy(from string, confirmed bool) error {
	return withStore(func(ctx context.Context, s *store.Store) error {
		settings, err := service.NewSettingsStore(ctx, s)
		if err != nil {
			return err
		}
		terminal := term.IsTerminal(int(os.Stdin.Fd()))
		if from == "" {
			if !terminal {
				return errors.New("请用 --from 指定旧面板的 SQLite 文件或 MySQL 连接串")
			}
			if from, err = (&legacyPrompt{}).ask(ctx); err != nil {
				return err
			}
		}
		run := legacyImport{from, service.NewImporter(s, settings)}
		report, err := run.execute(ctx, confirmed)
		if err != nil {
			return err
		}
		run.print(report)
		if !confirmed {
			fmt.Println("\n以上是检查结果，还没有写入数据")
			if !terminal {
				fmt.Println("加上 --yes 导入")
				return nil
			}
			fmt.Print("请先停止旧面板和 GoBoard，再开始导入。现在导入吗？[y/N]：")
			answer, err := readLine(ctx, os.Stdin)
			if err != nil {
				return err
			}
			if !strings.EqualFold(answer, "y") && !strings.EqualFold(answer, "yes") {
				return errCanceled
			}
			imported, err := run.execute(ctx, true)
			if err != nil {
				return err
			}
			if !reflect.DeepEqual(imported, report) {
				fmt.Println("\n检查之后旧面板的数据有变化，实际导入的结果：")
				run.print(imported)
			}
		}
		fmt.Println("\n导入完成，请启动面板")
		return nil
	})
}

// execute 每次重新打开旧面板的数据库，读取最新的数据。
func (i legacyImport) execute(ctx context.Context, commit bool) (*service.ImportReport, error) {
	source, err := legacy.Open(ctx, i.from)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	return i.importer.Run(ctx, source, commit)
}

func (legacyImport) print(report *service.ImportReport) {
	fmt.Println()
	for _, c := range report.Counts {
		if c.Read == 0 {
			continue
		}
		fmt.Printf("%s：共 %d，导入 %d\n", c.Name, c.Read, c.Imported)
	}
	if len(report.Notes) > 0 {
		fmt.Println("\n需要注意：")
	}
	for _, n := range report.Notes {
		fmt.Printf("- %s：%d 个，如%s\n", n.Text, n.Count, strings.Join(n.Examples, "、"))
	}
	fmt.Println("\n不会导入：后台路径、节点证书、插件、旧面板自身的运行日志")
}

// legacyPrompt 询问旧面板的数据库，已输入的内容在连接失败后作为默认值。
type legacyPrompt struct {
	kind, path, host, port, name, user string
}

// ask 重复询问，直到能够连接。
func (p *legacyPrompt) ask(ctx context.Context) (string, error) {
	for {
		from, err := p.read(ctx)
		if err != nil {
			return "", err
		}
		source, err := legacy.Open(ctx, from)
		if err == nil {
			return from, source.Close()
		}
		if ctx.Err() != nil {
			return "", errCanceled
		}
		fmt.Printf("\n%v\n请重新输入\n\n", err)
	}
}

func (p *legacyPrompt) read(ctx context.Context) (string, error) {
	for {
		if err := p.line(ctx, "旧面板的数据库类型，1 为 MySQL，2 为 SQLite", &p.kind, "1"); err != nil {
			return "", err
		}
		switch p.kind {
		case "1":
			return p.readMySQL(ctx)
		case "2":
			err := p.line(ctx, "SQLite 文件的路径", &p.path, "")
			return p.path, err
		default:
			p.kind = ""
		}
	}
}

func (p *legacyPrompt) readMySQL(ctx context.Context) (string, error) {
	for _, field := range []struct {
		label    string
		value    *string
		fallback string
	}{{"MySQL 地址", &p.host, "127.0.0.1"}, {"MySQL 端口", &p.port, "3306"}, {"数据库名", &p.name, ""}, {"MySQL 用户名", &p.user, ""}} {
		if err := p.line(ctx, field.label, field.value, field.fallback); err != nil {
			return "", err
		}
	}
	password, err := p.password(ctx)
	if err != nil {
		return "", err
	}
	cfg := mysql.NewConfig()
	cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(strings.Trim(p.host, "[]"), p.port)
	cfg.DBName, cfg.User, cfg.Passwd = p.name, p.user, password
	return cfg.FormatDSN(), nil
}

// line 询问一项，直接回车时使用上次输入的内容或 fallback，都没有时重新询问。
func (*legacyPrompt) line(ctx context.Context, label string, value *string, fallback string) error {
	fallback = cmp.Or(*value, fallback)
	if fallback != "" {
		label += " [" + fallback + "]"
	}
	for {
		fmt.Print(label + "：")
		answer, err := readLine(ctx, os.Stdin)
		if err != nil {
			return err
		}
		if *value = cmp.Or(answer, fallback); *value != "" {
			return nil
		}
	}
}

// password 读取密码，不显示输入的内容。
func (*legacyPrompt) password(ctx context.Context) (string, error) {
	fd := int(os.Stdin.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	fmt.Print("MySQL 密码（输入时不显示）：")
	defer fmt.Println()
	type result struct {
		password []byte
		err      error
	}
	done := make(chan result, 1)
	go func() {
		password, err := term.ReadPassword(fd)
		done <- result{password, err}
	}()
	select {
	case <-ctx.Done():
		// 读取仍在等待，由这里恢复显示
		_ = term.Restore(fd, state)
		return "", errCanceled
	case r := <-done:
		if r.err != nil {
			return "", errCanceled
		}
		return string(r.password), nil
	}
}
