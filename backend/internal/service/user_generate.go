package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/sync/errgroup"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

const (
	maxGenerate = 500
	// GenerateTimeout 短于常见反向代理的 60 秒时限，超时后不会创建任何用户
	GenerateTimeout = 50 * time.Second
)

// GenerateInput 描述要批量生成的用户。
type GenerateInput struct {
	// RequestID 决定邮箱中的随机字符，重复提交时因邮箱已存在而失败，不会再生成一批
	RequestID RequestID `json:"request_id"`
	// Prefix 在 Numbered 时必填，邮箱为 前缀_1、前缀_2……；否则在其后接随机字符
	Prefix   string `json:"prefix"`
	Numbered bool   `json:"numbered"`
	Domain   string `json:"domain"`
	Count    int    `json:"count"`
	// Password 为空时每个用户使用不同的随机密码
	Password  string     `json:"password"`
	PlanID    *int64     `json:"plan_id"`
	ExpiredAt *time.Time `json:"expired_at"`
	Remarks   string     `json:"remarks"`
}

// GeneratedUsers 是生成的用户及明文密码。密码只存在于内存，下载后无法再次取得。
type GeneratedUsers struct {
	rows      []db.UsersWithPlanRow
	passwords []string
	settings  *Settings
}

func (in *GenerateInput) emails() ([]string, error) {
	in.Domain = strings.TrimPrefix(strings.TrimSpace(in.Domain), "@")
	in.Prefix = strings.TrimSpace(in.Prefix)
	if in.Count < 1 || in.Count > maxGenerate {
		return nil, httpx.Invalidf("数量应在 1 到 %d 之间", maxGenerate)
	}
	if in.Numbered && in.Prefix == "" {
		return nil, httpx.Invalid("请填写邮箱前缀")
	}
	if err := in.RequestID.validate(); err != nil {
		return nil, err
	}
	emails := make([]string, in.Count)
	for i := range emails {
		local := in.Prefix + in.RequestID.suffix(i)
		if in.Numbered {
			local = fmt.Sprintf("%s_%d", in.Prefix, i+1)
		}
		email, err := normalizeEmail(local + "@" + in.Domain)
		if err != nil {
			return nil, err
		}
		emails[i] = email
	}
	return emails, nil
}

// Generate 由管理员 operator 批量新建用户，全部成功或全部不创建。计算密码哈希需要数十秒，期间断开连接或超时即取消。
func (a *Accounts) Generate(ctx context.Context, operator Actor, in GenerateInput) (*GeneratedUsers, error) {
	emails, err := in.emails()
	if err != nil {
		return nil, err
	}
	if in.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
		return nil, err
	}
	if err := normalizeRemarks(&in.Remarks); err != nil {
		return nil, err
	}
	if in.Password != "" {
		if err := validatePassword(in.Password); err != nil {
			return nil, err
		}
		// 导出时为防止公式注入而加的前缀会使密码不正确
		if startsFormula(in.Password) {
			return nil, httpx.Invalid("统一密码不能以 =、+、-、@ 开头")
		}
	}
	if !a.generating.TryLock() {
		return nil, httpx.Conflict("正在生成另一批用户，请稍后再试")
	}
	defer a.generating.Unlock()
	taken, err := a.store.ExistingEmails(ctx, emails)
	if err != nil {
		return nil, err
	}
	if len(taken) > 0 && !in.Numbered {
		return nil, httpx.Conflict("这批用户已经生成，密码只能在生成时下载")
	}
	if len(taken) > 0 {
		return nil, httpx.Conflictf("%d 个邮箱已被使用，如 %s", len(taken), taken[0])
	}

	out := &GeneratedUsers{settings: a.settings.Get(), passwords: make([]string, len(emails))}
	for i := range out.passwords {
		if out.passwords[i] = in.Password; in.Password == "" {
			out.passwords[i] = rand.Text()[:16]
		}
	}
	limited, cancel := context.WithTimeout(ctx, GenerateTimeout)
	defer cancel()
	hashes, err := hashAll(limited, out.passwords, in.Password != "")
	if err == nil {
		err = a.insertGenerated(limited, operator, in, emails, hashes, out)
	}
	if err != nil && limited.Err() != nil && ctx.Err() == nil {
		return nil, httpx.New(http.StatusServiceUnavailable, "busy", "生成时间过长，没有创建任何用户，请减少数量后重试")
	}
	return out, err
}

func (a *Accounts) insertGenerated(ctx context.Context, operator Actor, in GenerateInput, emails, hashes []string, out *GeneratedUsers) error {
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) (err error) {
		var ids []int64
		for i, email := range emails {
			id, err := a.insertUser(ctx, q, newUser{
				Email: email, PasswordHash: hashes[i], PlanID: in.PlanID, ExpiredAt: in.ExpiredAt, Remarks: in.Remarks,
			})
			if err != nil {
				return err
			}
			ids = append(ids, id)
		}
		// 计算哈希期间会话可能已经注销
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		// 在事务内读取，提交之后不再有会失败的步骤
		out.rows, err = q.UsersWithPlan(ctx, ids)
		return err
	})
}

// hashAll 计算密码的哈希。最多占用四分之一的核心，不使用登录的哈希名额。same 表示密码全部相同，只计算一次。
func hashAll(ctx context.Context, passwords []string, same bool) ([]string, error) {
	hashes := make([]string, len(passwords))
	work, ctx := errgroup.WithContext(ctx)
	work.SetLimit(max(1, runtime.GOMAXPROCS(0)/4))
	for i, password := range passwords {
		if same && i > 0 {
			break
		}
		work.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			hashes[i] = string(hash)
			return err
		})
	}
	err := work.Wait()
	if same {
		for i := range hashes {
			hashes[i] = hashes[0]
		}
	}
	return hashes, err
}

// WriteCSV 写出全部用户及密码。
func (g *GeneratedUsers) WriteCSV(w io.Writer, translate httpx.Translate) error {
	out, err := newCSV(w)
	if err != nil {
		return err
	}
	if err := out.row(
		translate(httpx.Term("邮箱")), translate(httpx.Term("密码")), translate(httpx.Term("套餐")), translate(httpx.Term("到期时间")),
		"UUID", translate(httpx.Term("注册时间")), translate(httpx.Term("订阅地址")),
	); err != nil {
		return err
	}
	for i := range g.rows {
		user := &g.rows[i].User
		if err := out.row(
			user.Email, g.passwords[i], g.rows[i].PlanName, csvTime(user.ExpiredAt, translate(httpx.Term("长期有效"))),
			user.Uuid, csvTime(&user.CreatedAt, ""), g.settings.SubscribeURL(user.SubscribeToken),
		); err != nil {
			return err
		}
	}
	return out.finish()
}
