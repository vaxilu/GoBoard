package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// CodePurpose 是邮箱验证码的用途，不同用途的验证码不能互用。
type CodePurpose string

const (
	CodeRegister      CodePurpose = "register"
	CodeResetPassword CodePurpose = "reset_password"
)

const (
	emailCodeJob = "account.email_code"
	loginLinkJob = "account.login_link"
	// mailCredentialTTL 是验证码和登录链接的有效期，从发出时算起
	mailCredentialTTL = 10 * time.Minute
	quickLoginTTL     = 2 * time.Minute

	codeDigits = 8
	// codeTriesPerNetwork 是同一网段对同一邮箱的验证码可以尝试的次数
	codeTriesPerNetwork = 5
	// maxCodeAttempts 是全部来源对一个验证码的尝试次数，达到后作废。攻击者需要 20 个网段才能用完。
	// 猜中的概率：每次发送最多产生一个新验证码，每个邮箱每种用途每天最多发 50 次，
	// 共 50 × 100 次尝试，除以 10^8 种验证码，即使持续攻击也只有每天 0.005%。
	maxCodeAttempts = 100
)

var (
	errInvalidCode      = httpx.Invalid("验证码不正确或已失效")
	errInvalidLoginLink = httpx.New(401, "invalid_login_link", "登录链接无效或已过期")
	errMailCooldown     = httpx.New(429, "rate_limited", "邮件已发送，请 1 分钟后再试")
)

// mailLimits 限制未登录访客触发的邮件，防止用本站轰炸他人邮箱。
type mailLimits struct {
	visitors *ratelimit.Visitors
	// cooldown 和 daily 按用途、邮箱和来源网段，他人反复请求不影响账号主人
	cooldown, daily *ratelimit.Limiter
	// mailbox 按用途和邮箱，限制全部来源给一个邮箱发信的总数
	mailbox *ratelimit.Limiter
	// total 是全站每种用途的上限，只计实际要发出的邮件
	total *ratelimit.Limiter
}

func newMailLimits() *mailLimits {
	return &mailLimits{
		visitors: ratelimit.NewVisitors(20, 200, time.Hour),
		cooldown: ratelimit.New(1, time.Minute),
		daily:    ratelimit.New(10, 24*time.Hour),
		mailbox:  ratelimit.New(50, 24*time.Hour),
		total:    ratelimit.New(500, time.Hour),
	}
}

// admitMail 检查人机验证和发送次数。结果与邮箱是否注册无关，调用方不能提前判断。
func (a *Accounts) admitMail(ctx context.Context, purpose, email, captchaToken, ip string) error {
	if !a.mailer.Available() {
		return ErrMailUnavailable
	}
	if !a.mails.visitors.Take(ip) {
		return httpx.ErrRateLimited
	}
	if err := a.captcha.Check(ctx, captchaToken, ip); err != nil {
		return err
	}
	// 别名收信到同一个邮箱，合并计数
	mailbox := purpose + "|" + canonicalEmail(email)
	source := mailbox + "|" + ratelimit.NetworkKey(ip)
	if !a.mails.cooldown.Take(source) {
		return errMailCooldown
	}
	if !a.mails.daily.Take(source) || !a.mails.mailbox.Take(mailbox) {
		return httpx.ErrRateLimited
	}
	return nil
}

type emailCodeRequest struct {
	Purpose     CodePurpose `json:"purpose"`
	Email       string      `json:"email"`
	RequestedAt time.Time   `json:"requested_at"`
}

// SendCode 发送邮箱验证码。用于找回密码时，邮箱没有注册也返回成功。
func (a *Accounts) SendCode(ctx context.Context, purpose CodePurpose, email, captchaToken string, client Client) error {
	settings := a.settings.Get()
	switch purpose {
	case CodeRegister:
		if !settings.Site.RegistrationEnabled {
			return httpx.ErrRegistrationClosed
		}
	case CodeResetPassword:
	default:
		return httpx.Invalid("验证码用途不正确")
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if purpose == CodeRegister {
		if err := settings.Safe.checkEmail(email); err != nil {
			return err
		}
	}
	if err := a.admitMail(ctx, string(purpose), email, captchaToken, client.IP); err != nil {
		return err
	}
	if purpose == CodeRegister {
		if _, err := a.store.UserByEmail(ctx, email); !errors.Is(err, sql.ErrNoRows) {
			if err == nil {
				err = errEmailTaken
			}
			return err
		}
		// 注册不隐瞒邮箱是否已被使用，可以直接告知；找回密码在 deliverCode 中检查
		if !a.mails.total.Take(string(purpose)) {
			return httpx.ErrRateLimited
		}
	}
	return a.jobs.Enqueue(ctx, a.store.Queries, emailCodeJob, emailCodeRequest{purpose, email, time.Now()}, JobOptions{Priority: JobUrgent})
}

const (
	mailExpired  = "等待时间过长，已放弃发送"
	mailExceeded = "超过全站每小时发信上限，已放弃发送"
)

// deliverCode 在发送时才生成验证码，任务内容和数据库里都没有明文。
func (a *Accounts) deliverCode(ctx context.Context, r emailCodeRequest) error {
	mail := Mail{Template: MailVerify, To: r.Email}
	if r.Purpose == CodeResetPassword {
		user, err := a.store.UserByEmail(ctx, r.Email)
		if ignoreNoRows(err) != nil {
			return err
		}
		if err != nil || user.Banned {
			// 同样保存验证码，使之后提交错误验证码时的耗时不会暴露邮箱是否注册
			_, err := a.saveCode(ctx, r.Purpose, r.Email)
			return err
		}
	}
	if time.Since(r.RequestedAt) > mailCredentialTTL {
		return a.mailer.drop(ctx, mail, mailExpired)
	}
	send := func() error {
		code, err := a.saveCode(ctx, r.Purpose, r.Email)
		if err != nil {
			return err
		}
		mail.Vars = map[string]string{"code": code, "minutes": mailCredentialMinutes}
		return a.mailer.deliver(ctx, mail)
	}
	if r.Purpose == CodeResetPassword {
		return a.withinTotal(ctx, string(r.Purpose), mail, send)
	}
	return send()
}

// withinTotal 在全站发信上限内执行 send，超过时放弃并写入发送日志。失败的发送不计数。
func (a *Accounts) withinTotal(ctx context.Context, purpose string, mail Mail, send func() error) error {
	if !a.mails.total.Take(purpose) {
		return a.mailer.drop(ctx, mail, mailExceeded)
	}
	err := send()
	if err != nil {
		a.mails.total.Refund(purpose)
	}
	return err
}

// saveCode 生成验证码并开始计算有效期，仍然有效的验证码继续使用。
func (a *Accounts) saveCode(ctx context.Context, purpose CodePurpose, email string) (string, error) {
	seed := make([]byte, 32)
	_, _ = rand.Read(seed)
	now := time.Now().UTC().Truncate(time.Second)
	err := a.store.SaveEmailCode(ctx, db.SaveEmailCodeParams{
		Purpose: string(purpose), Email: email, Seed: seed, ExpiresAt: now.Add(mailCredentialTTL), Now: now, ReuseBelow: maxCodeAttempts / 2,
	})
	if err != nil {
		return "", err
	}
	seed, err = a.store.EmailCodeSeed(ctx, db.EmailCodeSeedParams{Purpose: string(purpose), Email: email})
	return a.codeOf(purpose, email, seed), err
}

var mailCredentialMinutes = strconv.Itoa(int(mailCredentialTTL / time.Minute))

func (a *Accounts) codeOf(purpose CodePurpose, email string, seed []byte) string {
	n := binary.BigEndian.Uint64(a.tokens.Hash("email_code", string(purpose), email, string(seed)))
	return fmt.Sprintf("%0*d", codeDigits, n%100_000_000)
}

// checkCode 校验验证码并占用一次尝试，返回的种子交给 consumeCode，在完成操作的事务内核销。
func (a *Accounts) checkCode(ctx context.Context, purpose CodePurpose, email, code, ip string) ([]byte, error) {
	source := string(purpose) + "|" + email + "|" + ratelimit.NetworkKey(ip)
	if !a.codeTries.Take(source) {
		return nil, httpx.ErrRateLimited
	}
	n, err := a.store.TakeEmailCodeAttempt(ctx, db.TakeEmailCodeAttemptParams{
		Purpose: string(purpose), Email: email, Now: time.Now().UTC().Truncate(time.Second), MaxAttempts: maxCodeAttempts,
	})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errInvalidCode
	}
	seed, err := a.store.EmailCodeSeed(ctx, db.EmailCodeSeedParams{Purpose: string(purpose), Email: email})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvalidCode
	}
	if err != nil {
		return nil, err
	}
	if !hmac.Equal([]byte(a.codeOf(purpose, email, seed)), []byte(strings.TrimSpace(code))) {
		return nil, errInvalidCode
	}
	a.codeTries.Refund(source)
	return seed, nil
}

// consumeCode 核销验证码，并发使用同一个验证码时只有一个成功。
func consumeCode(ctx context.Context, q *db.Queries, purpose CodePurpose, email string, seed []byte) error {
	n, err := q.ConsumeEmailCode(ctx, db.ConsumeEmailCodeParams{Purpose: string(purpose), Email: email, Seed: seed})
	if err == nil && n == 0 {
		return errInvalidCode
	}
	return err
}

type RegisterInput struct {
	Email        string `json:"email"`
	Password     string `json:"password"`
	EmailCode    string `json:"email_code"`
	InviteCode   string `json:"invite_code"`
	CaptchaToken string `json:"captcha_token"`
}

// Register 注册账号并登录用户端。
func (a *Accounts) Register(ctx context.Context, in RegisterInput, client Client) (session *Session, err error) {
	settings := a.settings.Get()
	if !settings.Site.RegistrationEnabled {
		return nil, httpx.ErrRegistrationClosed
	}
	if !a.registers.Take(client.IP) {
		return nil, httpx.RateLimited(a.registers.Wait(client.IP))
	}
	if safe := settings.Safe; safe.RegisterLimitEnabled {
		limiter := a.registered.get(safe.RegisterLimitCount, safe.RegisterLimitMinutes)
		if !limiter.Take(client.IP) {
			return nil, httpx.RateLimited(limiter.Wait(client.IP))
		}
		defer func() {
			if err != nil {
				limiter.Refund(client.IP)
			}
		}()
	}
	if err := a.captcha.Check(ctx, in.CaptchaToken, client.IP); err != nil {
		return nil, err
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return nil, err
	}
	if err := settings.Safe.checkEmail(email); err != nil {
		return nil, err
	}
	if err := validatePassword(in.Password); err != nil {
		return nil, err
	}
	in.InviteCode = strings.TrimSpace(in.InviteCode)
	if settings.Invite.InviteRequired && in.InviteCode == "" {
		return nil, httpx.Invalid("请填写邀请码")
	}
	var code []byte
	if settings.Safe.EmailVerificationEnabled {
		if code, err = a.checkCode(ctx, CodeRegister, email, in.EmailCode, client.IP); err != nil {
			return nil, err
		}
	}
	hash, err := a.hash(ctx, in.Password)
	if err != nil {
		return nil, err
	}
	user := newUser{Email: email, PasswordHash: hash}
	if settings.Site.TrialPlanID != nil {
		expiredAt := time.Now().UTC().Truncate(time.Second).Add(settings.Site.trialPeriod())
		user.PlanID, user.ExpiredAt = settings.Site.TrialPlanID, &expiredAt
	}
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if code != nil {
			if err := consumeCode(ctx, q, CodeRegister, email, code); err != nil {
				return err
			}
		}
		invite, err := findInvite(ctx, q, in.InviteCode, settings.Invite)
		if err != nil {
			return err
		}
		user.InviterID = invite.inviterID
		id, err := a.insertUser(ctx, q, user)
		if store.IsMissingReference(err) {
			// 邀请人刚被删除
			return store.ErrRetry
		}
		if err != nil {
			return err
		}
		if err := invite.redeem(ctx, q); err != nil {
			return err
		}
		session, err = a.createSession(ctx, q, auth.AudienceUser, id, 0, client)
		return err
	})
	return session, err
}

type ResetPasswordInput struct {
	Email     string `json:"email"`
	EmailCode string `json:"email_code"`
	Password  string `json:"password"`
}

// ResetPassword 凭邮箱验证码设置新密码，注销全部会话，并解除绑定的 Telegram 账号。
func (a *Accounts) ResetPassword(ctx context.Context, in ResetPasswordInput, client Client) error {
	if !a.resetTries.Take(client.IP) {
		return httpx.ErrRateLimited
	}
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return err
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	code, err := a.checkCode(ctx, CodeResetPassword, email, in.EmailCode, client.IP)
	if err != nil {
		return err
	}
	hash, err := a.hash(ctx, in.Password)
	if err != nil {
		return err
	}
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := q.LockUserByEmail(ctx, email)
		if errors.Is(err, sql.ErrNoRows) {
			return errInvalidCode
		}
		if err != nil {
			return err
		}
		// 验证码正确说明是邮箱的主人
		if user.Banned {
			return httpx.ErrAccountBanned
		}
		if err := consumeCode(ctx, q, CodeResetPassword, email, code); err != nil {
			return err
		}
		if err := setPassword(ctx, q, user.ID, hash); err != nil || user.TelegramID == nil {
			return err
		}
		return a.mailer.Send(ctx, q, Mail{Template: MailNotify, To: user.Email, Vars: map[string]string{
			"subject": "密码已重置",
			"content": fmt.Sprintf("你的密码已重置，绑定的 Telegram 账号（ID：%d）已同时解除。\n需要继续使用机器人时，请登录网站，在“账号”页重新绑定。", *user.TelegramID),
		}})
	})
}

// mailLinkPurpose 是邮件登录在发信限制中的用途
const mailLinkPurpose = "login_link"

type loginLinkRequest struct {
	Email       string    `json:"email"`
	Redirect    string    `json:"redirect"`
	RequestedAt time.Time `json:"requested_at"`
}

// SendLoginLink 发送登录链接，邮箱没有注册时也返回成功。
func (a *Accounts) SendLoginLink(ctx context.Context, email, redirect, captchaToken string, client Client) error {
	if !a.settings.Get().Safe.LoginByMailLink {
		return httpx.ErrNotFound
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	if err := validateRedirect(redirect); err != nil {
		return err
	}
	if err := a.admitMail(ctx, mailLinkPurpose, email, captchaToken, client.IP); err != nil {
		return err
	}
	return a.jobs.Enqueue(ctx, a.store.Queries, loginLinkJob, loginLinkRequest{email, redirect, time.Now()}, JobOptions{Priority: JobUrgent})
}

func (a *Accounts) deliverLoginLink(ctx context.Context, r loginLinkRequest) error {
	settings := a.settings.Get()
	if !settings.Safe.LoginByMailLink {
		return nil
	}
	user, err := a.store.UserByEmail(ctx, r.Email)
	if err != nil || user.Banned {
		return ignoreNoRows(err)
	}
	mail := Mail{Template: MailLogin, To: user.Email}
	if time.Since(r.RequestedAt) > mailCredentialTTL {
		return a.mailer.drop(ctx, mail, mailExpired)
	}
	return a.withinTotal(ctx, mailLinkPurpose, mail, func() error {
		path, _, err := a.createLoginPath(ctx, user.ID, r.Redirect, mailCredentialTTL, func(_ *db.Queries, current *db.User) error {
			// 与 revokeLogins 同时执行时，在它之后才写入的令牌不会被作废
			if current.Email != user.Email || current.TokenVersion != user.TokenVersion || current.Banned {
				return errLinkRevoked
			}
			return nil
		})
		if errors.Is(err, errLinkRevoked) {
			return nil
		}
		if err != nil {
			return err
		}
		mail.Vars = map[string]string{"link": settings.Site.SiteURL + path, "minutes": mailCredentialMinutes}
		return a.mailer.deliver(ctx, mail)
	})
}

// errLinkRevoked 表示生成登录链接期间账号被封禁，或更换了密码、邮箱。
var errLinkRevoked = errors.New("账号状态已变化")

// QuickLogin 生成在其他设备或客户端打开用户端的登录路径，拼接在用户端网址后使用。
func (a *Accounts) QuickLogin(ctx context.Context, actor Actor, redirect string) (path string, expiresAt time.Time, err error) {
	if err := validateRedirect(redirect); err != nil {
		return "", time.Time{}, err
	}
	if !a.quickLogins.Take(strconv.FormatInt(actor.UserID, 10)) {
		return "", time.Time{}, httpx.ErrRateLimited
	}
	return a.createLoginPath(ctx, actor.UserID, redirect, quickLoginTTL, func(q *db.Queries, _ *db.User) error { return actor.confirm(ctx, q) })
}

// createLoginPath 生成一次性登录路径。令牌放在 # 之后，不会发给服务器，也就不会出现在访问日志中。
// check 在锁定用户之后、写入令牌之前执行，参数是用户的当前状态。
func (a *Accounts) createLoginPath(
	ctx context.Context, userID int64, redirect string, ttl time.Duration, check func(*db.Queries, *db.User) error,
) (string, time.Time, error) {
	token := rand.Text()
	expiresAt := time.Now().UTC().Truncate(time.Second).Add(ttl)
	err := a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := q.LockUser(ctx, userID)
		if err != nil {
			return notFound(err)
		}
		if err := check(q, &user); err != nil {
			return err
		}
		return q.CreateLoginToken(ctx, db.CreateLoginTokenParams{TokenHash: a.loginTokenHash(token), UserID: userID, ExpiresAt: expiresAt})
	})
	fragment := url.Values{"token": {token}}
	if redirect != "" {
		fragment.Set("redirect", redirect)
	}
	return "/login#" + fragment.Encode(), expiresAt, err
}

func (a *Accounts) loginTokenHash(token string) []byte { return a.tokens.Hash("login_token", token) }

// LoginWithToken 用一次性令牌登录用户端。
func (a *Accounts) LoginWithToken(ctx context.Context, token string, client Client) (session *Session, err error) {
	visitors := a.logins[auth.AudienceUser]
	if !visitors.Take(client.IP) {
		return nil, httpx.RateLimited(visitors.Wait(client.IP))
	}
	hash := a.loginTokenHash(token)
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		userID, err := q.LoginTokenUser(ctx, db.LoginTokenUserParams{TokenHash: hash, Now: time.Now().UTC().Truncate(time.Second)})
		if err != nil {
			return err
		}
		// 与 revokeLogins 一致，先锁用户再删令牌
		user, err := q.LockUser(ctx, userID)
		if err != nil {
			return err
		}
		n, err := q.DeleteLoginToken(ctx, hash)
		if err != nil {
			return err
		}
		if n == 0 {
			return errInvalidLoginLink
		}
		if user.Banned {
			return httpx.ErrAccountBanned
		}
		session, err = a.createSession(ctx, q, auth.AudienceUser, user.ID, user.TokenVersion, client)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errInvalidLoginLink
	}
	if err != nil {
		return nil, err
	}
	visitors.Refund(client.IP)
	return session, nil
}

// SetReminders 修改用户的到期与流量提醒开关。
func (a *Accounts) SetReminders(ctx context.Context, userID int64, expire, traffic bool) error {
	return a.store.SetReminders(ctx, db.SetRemindersParams{RemindExpire: expire, RemindTraffic: traffic, ID: userID})
}

// validateRedirect 只接受站内路径，空串表示首页。
func validateRedirect(path string) error {
	if path == "" || len(path) <= 200 && isVisibleASCII(path) && strings.HasPrefix(path, "/") &&
		!strings.HasPrefix(path, "//") && !strings.Contains(path, `\`) {
		return nil
	}
	return httpx.Invalid("跳转地址不正确")
}

// checkEmail 按系统设置检查邮箱能否用于注册，email 已经规范化。
func (s *SafeSettings) checkEmail(email string) error {
	if s.EmailSuffixWhitelistEnabled && !slices.Contains(s.EmailSuffixWhitelist, domainOf(email)) {
		return httpx.Invalid("不支持使用该邮箱注册，请更换邮箱")
	}
	if s.EmailAliasBlocked && canonicalEmail(email) != email {
		return httpx.Invalid("不支持使用邮箱别名注册")
	}
	return nil
}

// canonicalEmail 返回别名对应的邮箱：去掉 + 之后的部分，Gmail 另外忽略点号，googlemail.com 与 gmail.com 相同。
func canonicalEmail(email string) string {
	domain := domainOf(email)
	local, _, _ := strings.Cut(strings.TrimSuffix(email, "@"+domain), "+")
	if domain == "gmail.com" || domain == "googlemail.com" {
		domain, local = "gmail.com", strings.ReplaceAll(local, ".", "")
	}
	return local + "@" + domain
}

func ignoreNoRows(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}
