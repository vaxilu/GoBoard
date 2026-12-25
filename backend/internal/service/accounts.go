// Package service 承载用户端、管理端和节点共用的业务逻辑，可预期的业务错误用 *httpx.Error 返回。
package service

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/mail"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/net/idna"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Accounts 负责登录、注册和用户管理。
type Accounts struct {
	store    *store.Store
	tokens   *auth.Tokens
	settings *SettingsStore
	resets   *Resets
	mailer   *Mailer
	jobs     *Jobs
	captcha  *Captcha

	// bcrypt 是 CPU 密集操作，限制并发避免登录请求占满所有核心
	hashSlots chan struct{}
	// 账号不存在时也与它比较一次，使响应时间与密码错误时一致
	dummyHash []byte

	// 不按邮箱限流：任何人都能用错误密码耗尽别人的次数，把对方锁在外面
	// 两端分开计数，用户端的失败尝试不影响同一出口 IP 的管理员登录
	logins    map[auth.Audience]*ratelimit.Visitors
	registers *ratelimit.Visitors
	passwords *ratelimit.Limiter
	// 登录成功不占访客次数，但同一账号反复登录会占满哈希名额，因此按账号另设上限
	loginsByUser *ratelimit.Limiter
	// 系统设置中的密码错误限制，键为访客 IP 加邮箱，其他地址的失败尝试不影响账号主人
	passwordErrors tunable[*ratelimit.Limiter]
	// 系统设置中的注册限制，只计成功的注册
	registered tunable[*ratelimit.Visitors]

	quickLogins *ratelimit.Limiter
	mails       *mailLimits
	resetTries  *ratelimit.Visitors
	// codeTries 按验证码和来源网段，他人的错误尝试不占用账号主人的次数
	codeTries *ratelimit.Limiter

	// generating 使批量生成依次进行，避免占用更多核心
	generating sync.Mutex
}

// AccountDeps 是 Accounts 依赖的其他模块。
type AccountDeps struct {
	Tokens   *auth.Tokens
	Settings *SettingsStore
	Resets   *Resets
	Mailer   *Mailer
	Jobs     *Jobs
	Captcha  *Captcha
}

func NewAccounts(s *store.Store, deps AccountDeps) (*Accounts, error) {
	dummy, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	a := &Accounts{
		store:     s,
		tokens:    deps.Tokens,
		settings:  deps.Settings,
		resets:    deps.Resets,
		mailer:    deps.Mailer,
		jobs:      deps.Jobs,
		captcha:   deps.Captcha,
		hashSlots: make(chan struct{}, max(1, runtime.GOMAXPROCS(0)/2)),
		dummyHash: dummy,
		logins: map[auth.Audience]*ratelimit.Visitors{
			auth.AudienceUser:  ratelimit.NewVisitors(20, 200, 15*time.Minute),
			auth.AudienceAdmin: ratelimit.NewVisitors(20, 200, 15*time.Minute),
		},
		registers:      ratelimit.NewVisitors(10, 100, time.Hour),
		passwords:      ratelimit.New(10, 15*time.Minute),
		loginsByUser:   ratelimit.New(30, 15*time.Minute),
		passwordErrors: tunable[*ratelimit.Limiter]{build: ratelimit.New},
		registered: tunable[*ratelimit.Visitors]{build: func(count int, window time.Duration) *ratelimit.Visitors {
			return ratelimit.NewVisitors(count, 10*count, window)
		}},
		quickLogins: ratelimit.New(30, 15*time.Minute),
		mails:       newMailLimits(),
		resetTries:  ratelimit.NewVisitors(20, 200, 15*time.Minute),
		codeTries:   ratelimit.New(codeTriesPerNetwork, mailCredentialTTL),
	}
	a.jobs.Handle(emailCodeJob, a.deliverCode)
	a.jobs.Handle(loginLinkJob, a.deliverLoginLink)
	return a, nil
}

// tunable 是次数和时长由系统设置决定的限流器，设置变化后重新计数。
type tunable[T any] struct {
	build func(count int, window time.Duration) T

	mu             sync.Mutex
	count, minutes int32
	limiter        T
}

func (t *tunable[T]) get(count, minutes int32) T {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.count != count || t.minutes != minutes {
		t.count, t.minutes, t.limiter = count, minutes, t.build(int(count), time.Duration(minutes)*time.Minute)
	}
	return t.limiter
}

// Login 校验账号密码并建立会话，登录管理端还要求账号是管理员。
// 失败原因返回同一个错误，不泄露账号是否存在；只有密码正确时才告知用户端的账号已被封禁。
func (a *Accounts) Login(ctx context.Context, aud auth.Audience, email, password string, client Client) (*Session, error) {
	visitors := a.logins[aud]
	if !visitors.Take(client.IP) {
		return nil, httpx.RateLimited(visitors.Wait(client.IP))
	}
	var user db.User
	found := false
	if normalized, err := normalizeEmail(email); err == nil {
		email = normalized
		user, err = a.store.UserByEmail(ctx, email)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		found = err == nil
	}
	safe := a.settings.Get().Safe
	errorsLimiter := a.passwordErrors.get(safe.PasswordLimitCount, safe.PasswordLimitMinutes)
	errorsKey := string(aud) + "|" + ratelimit.IPKey(client.IP) + "|" + email
	// 过长的内容不可能是邮箱，不占用内存计数
	limited := safe.PasswordLimitEnabled && len(email) <= maxEmailLength
	if limited && !errorsLimiter.Take(errorsKey) {
		visitors.Refund(client.IP)
		return nil, httpx.RateLimited(errorsLimiter.Wait(errorsKey))
	}
	hash := a.dummyHash
	if found {
		hash = []byte(user.PasswordHash)
	}
	matched, err := a.compare(ctx, hash, password)
	if err != nil {
		// 服务繁忙，密码未经校验
		visitors.Refund(client.IP)
		if limited {
			errorsLimiter.Refund(errorsKey)
		}
		return nil, err
	}
	if !found || !matched || (aud == auth.AudienceAdmin && (user.Banned || !user.IsAdmin)) {
		return nil, httpx.ErrInvalidCredentials
	}
	if limited {
		errorsLimiter.Reset(errorsKey)
	}
	if user.Banned {
		return nil, httpx.ErrAccountBanned
	}
	if a.loginsByUser.Take(strconv.FormatInt(user.ID, 10)) {
		visitors.Refund(client.IP)
	}
	return a.startSession(ctx, aud, &user, client)
}

// ChangePassword 修改密码并注销该账号的全部会话，为当前设备建立新会话。unbind 表示同时解除绑定的 Telegram 账号。
func (a *Accounts) ChangePassword(ctx context.Context, aud auth.Audience, user *db.User, current, next string, unbind bool, client Client) (*Session, error) {
	key := strconv.FormatInt(user.ID, 10)
	if !a.passwords.Take(key) {
		return nil, httpx.ErrRateLimited
	}
	matched, err := a.compare(ctx, []byte(user.PasswordHash), current)
	if err != nil {
		return nil, err
	}
	if !matched {
		return nil, httpx.Invalid("当前密码不正确")
	}
	hash, err := a.hash(ctx, next)
	if err != nil {
		return nil, err
	}
	var session *Session
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		n, err := q.ChangePassword(ctx, db.ChangePasswordParams{PasswordHash: hash, ID: user.ID, TokenVersion: user.TokenVersion})
		if err != nil {
			return err
		}
		if n == 0 {
			return httpx.ErrUnauthorized
		}
		if err := revokeLogins(ctx, q, user.ID); err != nil {
			return err
		}
		if unbind {
			if err := unbindTelegram(ctx, q, user.ID); err != nil {
				return err
			}
		}
		session, err = a.createSession(ctx, q, aud, user.ID, user.TokenVersion+1, client)
		return err
	})
	if err != nil {
		return nil, err
	}
	a.passwords.Refund(key)
	return session, nil
}

// SetPassword 由管理员 operator 设置用户的密码。
func (a *Accounts) SetPassword(ctx context.Context, operator Actor, id int64, password string) error {
	hash, err := a.hash(ctx, password)
	if err != nil {
		return err
	}
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := lockByAdmin(ctx, q, operator, id); err != nil {
			return err
		}
		return setPassword(ctx, q, id, hash)
	})
}

// setPassword 更换不由本人在登录后修改的密码：账号可能已失控，因此注销全部会话并解除绑定的 Telegram 账号。
func setPassword(ctx context.Context, q *db.Queries, id int64, hash string) error {
	if err := affected(q.UpdatePassword(ctx, db.UpdatePasswordParams{PasswordHash: hash, ID: id})); err != nil {
		return err
	}
	if err := unbindTelegram(ctx, q, id); err != nil {
		return err
	}
	return revokeLogins(ctx, q, id)
}

// CreateAdmin 创建管理员；邮箱已存在时重置其密码、解除绑定的 Telegram 账号并设为管理员。返回随机生成的密码。
func (a *Accounts) CreateAdmin(ctx context.Context, email string) (password string, err error) {
	if email, err = normalizeEmail(email); err != nil {
		return "", err
	}
	password = rand.Text()
	hash, err := a.hash(ctx, password)
	if err != nil {
		return "", err
	}
	return password, a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		n, err := q.PromoteAdmin(ctx, db.PromoteAdminParams{PasswordHash: hash, Email: email})
		if err != nil {
			return err
		}
		if n == 0 {
			_, err = a.insertUser(ctx, q, newUser{Email: email, PasswordHash: hash, IsAdmin: true})
			return err
		}
		user, err := q.UserByEmail(ctx, email)
		if err != nil {
			return err
		}
		if err := unbindTelegram(ctx, q, user.ID); err != nil {
			return err
		}
		return revokeLogins(ctx, q, user.ID)
	})
}

type CreateUserInput struct {
	Email     string     `json:"email"`
	Password  string     `json:"password"`
	PlanID    *int64     `json:"plan_id"`
	ExpiredAt *time.Time `json:"expired_at"`
	// InviterEmail 为空表示没有邀请人
	InviterEmail string `json:"inviter_email"`
	Discount     *int32 `json:"discount"`
	Balance      int64  `json:"balance"`
	Remarks      string `json:"remarks"`
}

// Create 由管理员 operator 新建用户。
func (a *Accounts) Create(ctx context.Context, operator Actor, in CreateUserInput) (int64, error) {
	email, err := normalizeEmail(in.Email)
	if err != nil {
		return 0, err
	}
	if in.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
		return 0, err
	}
	if err := validatePercent("专属折扣", in.Discount); err != nil {
		return 0, err
	}
	if err := normalizeRemarks(&in.Remarks); err != nil {
		return 0, err
	}
	if in.Balance < 0 || in.Balance > maxBalance {
		return 0, errBalanceRange
	}
	hash, err := a.hash(ctx, in.Password)
	if err != nil {
		return 0, err
	}
	var id int64
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user := newUser{
			Email: email, PasswordHash: hash, PlanID: in.PlanID, ExpiredAt: in.ExpiredAt, Discount: in.Discount, Remarks: in.Remarks,
		}
		if user.InviterID, err = resolveInviter(ctx, q, 0, in.InviterEmail); err != nil {
			return err
		}
		if id, err = a.insertUser(ctx, q, user); err != nil {
			return err
		}
		// 计算密码哈希可能等待数秒
		if err := operator.confirm(ctx, q); err != nil {
			return err
		}
		return BalanceChange{
			UserID: id, Account: AccountBalance, Kind: BalanceByAdmin, Amount: in.Balance, OperatorID: &operator.UserID,
		}.Apply(ctx, q)
	})
	return id, err
}

type newUser struct {
	Email, PasswordHash string
	IsAdmin             bool
	PlanID              *int64
	ExpiredAt           *time.Time
	InviterID           *int64
	Discount            *int32
	Remarks             string
}

// insertUser 在事务内新建用户，额度和限制取自套餐，提醒开关取自系统设置。
func (a *Accounts) insertUser(ctx context.Context, q *db.Queries, u newUser) (int64, error) {
	settings := a.settings.Get()
	params := db.CreateUserParams{
		Email: u.Email, PasswordHash: u.PasswordHash, IsAdmin: u.IsAdmin, Uuid: uuid.NewString(), SubscribeToken: newSubscribeToken(),
		PlanID: u.PlanID, ExpiredAt: u.ExpiredAt, InviterID: u.InviterID, Discount: u.Discount, Remarks: u.Remarks,
		RemindExpire: settings.Subscribe.DefaultRemindExpire, RemindTraffic: settings.Subscribe.DefaultRemindTraffic,
	}
	if u.PlanID != nil {
		plan, err := q.LockPlan(ctx, *u.PlanID)
		if err != nil {
			return 0, missingPlan(err)
		}
		params.TrafficLimit, params.SpeedLimit, params.DeviceLimit = plan.TrafficLimit, plan.SpeedLimit, plan.DeviceLimit
		params.NextResetAt = settings.NextReset(ResetMethod(plan.ResetMethod), time.Now(), u.ExpiredAt)
	}
	id, err := q.CreateUser(ctx, params)
	if store.IsDuplicate(err) {
		return 0, errEmailTaken
	}
	return id, err
}

var errEmailTaken = httpx.Conflict("邮箱已被使用")

type UpdateUserInput struct {
	// Version 是读取用户时得到的版本，用于发现同时进行的修改
	Version      int32      `json:"version"`
	Email        string     `json:"email"`
	PlanID       *int64     `json:"plan_id"`
	ExpiredAt    *time.Time `json:"expired_at"`
	TrafficLimit int64      `json:"traffic_limit"`
	SpeedLimit   *int32     `json:"speed_limit"`
	DeviceLimit  *int32     `json:"device_limit"`
	Banned       bool       `json:"banned"`
	IsAdmin      bool       `json:"is_admin"`
	// Upload、Download 是已用流量，nil 表示不修改，以免覆盖编辑期间节点上报的流量
	Upload   *int64 `json:"upload"`
	Download *int64 `json:"download"`
	// Discount 是减免的百分比
	Discount       *int32         `json:"discount"`
	CommissionMode CommissionMode `json:"commission_mode"`
	CommissionRate *int32         `json:"commission_rate"`
	// InviterEmail 为 nil 时不修改邀请人，为空串时清除
	InviterEmail  *string `json:"inviter_email"`
	Remarks       string  `json:"remarks"`
	RemindExpire  bool    `json:"remind_expire"`
	RemindTraffic bool    `json:"remind_traffic"`
}

func (in *UpdateUserInput) normalize() (err error) {
	if in.Email, err = normalizeEmail(in.Email); err != nil {
		return err
	}
	if in.ExpiredAt, err = normalizeExpiry(in.ExpiredAt); err != nil {
		return err
	}
	if err := validateLimits(in.TrafficLimit, in.SpeedLimit, in.DeviceLimit); err != nil {
		return err
	}
	for _, used := range []*int64{in.Upload, in.Download} {
		if used != nil && (*used < 0 || *used > maxTraffic) {
			return httpx.Invalid("已用流量不正确")
		}
	}
	if err := validatePercent("专属折扣", in.Discount); err != nil {
		return err
	}
	if err := validatePercent("返佣比例", in.CommissionRate); err != nil {
		return err
	}
	if in.CommissionMode = cmp.Or(in.CommissionMode, CommissionSystem); !in.CommissionMode.valid() {
		return httpx.Invalid("返佣方式不正确")
	}
	return normalizeRemarks(&in.Remarks)
}

// keepGifts 返回修改后额度与设备数中仍属于礼品卡的部分：更换套餐时按管理员填写的数值，不再保留；降低时先减礼品卡的部分。
func (in *UpdateUserInput) keepGifts(old *db.User, limit int64) (traffic int64, devices int32) {
	if in.PlanID == nil || old.PlanID == nil || *in.PlanID != *old.PlanID {
		return 0, 0
	}
	traffic = max(0, old.GiftTraffic-max(0, old.TrafficLimit-limit))
	if in.DeviceLimit != nil && old.DeviceLimit != nil {
		devices = max(0, old.GiftDevices-max(0, *old.DeviceLimit-*in.DeviceLimit))
	}
	return traffic, devices
}

// Update 由管理员 operator 修改用户。
func (a *Accounts) Update(ctx context.Context, operator Actor, id int64, in UpdateUserInput) error {
	if operator.UserID == id && (in.Banned || !in.IsAdmin) {
		return httpx.Conflict("不能封禁自己或取消自己的管理员身份")
	}
	if err := in.normalize(); err != nil {
		return err
	}
	err := a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		var planIDs []int64
		if in.PlanID != nil {
			planIDs = append(planIDs, *in.PlanID)
		}
		old, err := lockByAdmin(ctx, q, operator, id, planIDs...)
		if err != nil {
			return err
		}
		var next *time.Time
		if in.PlanID != nil {
			plan := old.Plans[*in.PlanID]
			if plan == nil {
				return missingPlan(sql.ErrNoRows)
			}
			next = a.settings.Get().NextReset(ResetMethod(plan.ResetMethod), time.Now(), in.ExpiredAt)
		}
		// 整行覆盖会撤销别人刚做的封禁或管理员变更
		if old.Version != in.Version {
			return httpx.Conflict("该用户刚被修改过，请关闭后重新编辑")
		}
		// 其他操作先确认会话、再锁定订单，这里的顺序也要如此
		if in.Banned {
			err = q.DeleteUserSessions(ctx, id)
		} else if !in.IsAdmin {
			err = q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: id, Audience: string(auth.AudienceAdmin)})
		}
		if err != nil {
			return err
		}
		trafficLimit := in.TrafficLimit
		// 补上已到时间但定时任务尚未执行的重置，之后才能改写下次时间
		if resetDue(time.Now(), old.NextResetAt, old.ExpiredAt) {
			limit := old.TrafficLimit
			if err := a.resets.Reset(ctx, q, &old.User, old.Plan(), ResetReason{Source: ResetScheduled}); err != nil {
				return err
			}
			// 重置时扣除的礼品卡流量不能随表单中的额度恢复
			trafficLimit = max(0, trafficLimit-(limit-old.TrafficLimit))
		}
		// 改邮箱后，发到原邮箱的登录链接和验证码不能再用
		if in.Email != old.Email {
			if err := discardCredentials(ctx, q, id); err != nil {
				return err
			}
		}
		inviterID := old.InviterID
		if in.InviterEmail != nil {
			if inviterID, err = resolveInviter(ctx, q, id, *in.InviterEmail); err != nil {
				return err
			}
		}
		if err := moveOrders(ctx, q, db.User{ID: id, ExpiredAt: in.ExpiredAt}); err != nil {
			return err
		}
		giftTraffic, giftDevices := in.keepGifts(&old.User, trafficLimit)
		if err := q.UpdateUser(ctx, db.UpdateUserParams{
			Email: in.Email, PlanID: in.PlanID, ExpiredAt: in.ExpiredAt, NextResetAt: next, TrafficLimit: trafficLimit,
			SpeedLimit: in.SpeedLimit, DeviceLimit: in.DeviceLimit, Banned: in.Banned, IsAdmin: in.IsAdmin,
			Discount: in.Discount, CommissionMode: string(in.CommissionMode), CommissionRate: in.CommissionRate, InviterID: inviterID,
			Remarks: in.Remarks, RemindExpire: in.RemindExpire, RemindTraffic: in.RemindTraffic,
			GiftTraffic: giftTraffic, GiftDevices: giftDevices, ID: id,
		}); err != nil {
			return err
		}
		if in.Upload != nil || in.Download != nil {
			used := db.SetUserTrafficParams{Upload: old.Upload, Download: old.Download, ID: id}
			if in.Upload != nil {
				used.Upload = *in.Upload
			}
			if in.Download != nil {
				used.Download = *in.Download
			}
			if err := q.SetUserTraffic(ctx, used); err != nil {
				return err
			}
			if err := q.LowerCarriedTraffic(ctx, db.LowerCarriedTrafficParams{Used: used.Upload + used.Download, UserID: &id}); err != nil {
				return err
			}
		}
		if in.Banned {
			return discardCredentials(ctx, q, id)
		}
		return nil
	})
	if store.IsDuplicate(err) {
		return errEmailTaken
	}
	return err
}

// resolveInviter 返回邀请人的 ID，email 为空时返回 nil。userID 是被邀请的用户，新用户传 0。
// 沿途的上级加共享锁：两个用户同时互设为邀请人时会死锁，由 Store.Tx 重试其中一个，此时能看到对方的修改。
func resolveInviter(ctx context.Context, q *db.Queries, userID int64, email string) (*int64, error) {
	if email == "" {
		return nil, nil
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return nil, err
	}
	inviter, err := q.UserByEmail(ctx, email)
	seen := map[int64]bool{}
	for next := &inviter.ID; err == nil && next != nil && !seen[*next]; {
		if *next == userID {
			return nil, httpx.Invalid("不能把自己或自己的下级设为邀请人")
		}
		seen[*next] = true
		next, err = q.ShareInviter(ctx, *next)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.Invalid("邀请人不存在")
	}
	return &inviter.ID, err
}

// UnbindTelegram 解除用户绑定的 Telegram 账号。
func (a *Accounts) UnbindTelegram(ctx context.Context, id int64) error {
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error { return unbindTelegram(ctx, q, id) })
}

// unbindTelegram 解除用户绑定的 Telegram 账号并作废绑定码，否则此前取得绑定码的人可以重新绑定。
func unbindTelegram(ctx context.Context, q *db.Queries, id int64) error {
	if err := affected(q.UnbindTelegram(ctx, id)); err != nil {
		return err
	}
	return q.DeleteTelegramBindCode(ctx, id)
}

func (a *Accounts) Delete(ctx context.Context, operator Actor, id int64) error {
	if operator.UserID == id {
		return httpx.Conflict("不能删除自己")
	}
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := lockByAdmin(ctx, q, operator, id)
		if err != nil {
			return err
		}
		return deleteUser(ctx, q, &user.User)
	})
}

// lockByAdmin 与 LockUserWithPlans 相同，同时按 ID 升序锁定操作者并确认其仍是管理员、会话没有被注销：
// 两个管理员同时互相删除、降级、封禁或改密码时，后执行的一个失败，不会失去全部管理员。
func lockByAdmin(ctx context.Context, q *db.Queries, operator Actor, id int64, planIDs ...int64) (*LockedUser, error) {
	users, plans, err := lockUsersWithPlans(ctx, q, []int64{operator.UserID, id}, planIDs...)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(users, func(u db.User) bool { return u.ID == operator.UserID && u.IsAdmin && !u.Banned }) {
		return nil, httpx.ErrUnauthorized
	}
	if err := operator.confirm(ctx, q); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(users, func(u db.User) bool { return u.ID == id })
	if i < 0 {
		return nil, httpx.ErrNotFound
	}
	return &LockedUser{User: users[i], Plans: plans}, nil
}

// deleteUser 删除用户及其数据，用户必须已在 q 的事务内锁定。返回 *httpx.Error 时没有修改任何数据。
func deleteUser(ctx context.Context, q *db.Queries, user *db.User) error {
	pending, err := q.HasPendingWithdrawal(ctx, &user.ID)
	if err != nil {
		return err
	}
	if pending {
		return httpx.Conflict("该用户有待审核的提现，请先审核")
	}
	if err := detachOrders(ctx, q, user); err != nil {
		return err
	}
	if err := affected(q.DeleteUser(ctx, user.ID)); err != nil {
		return err
	}
	return q.DeleteUserStats(ctx, user.ID)
}

// ResetTraffic 由管理员 operator 清零用户的用量，note 是可选的原因。
func (a *Accounts) ResetTraffic(ctx context.Context, operator, id int64, note string) error {
	if err := normalizeText("原因", &note, maxNote); err != nil {
		return err
	}
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := LockUserWithPlans(ctx, q, id)
		if err != nil {
			return notFound(err)
		}
		return a.resets.Reset(ctx, q, &user.User, user.Plan(), ResetReason{Source: ResetByAdmin, OperatorID: &operator, Note: note})
	})
}

// ResetSubscription 由用户本人或管理员 actor 更换订阅令牌和连接凭据，返回新的订阅令牌。unbind 表示同时解除绑定的 Telegram 账号，
// 否则对方仍能通过机器人取得新的订阅地址。
func (a *Accounts) ResetSubscription(ctx context.Context, actor Actor, id int64, unbind bool) (string, error) {
	token := newSubscribeToken()
	return token, a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := actor.lock(ctx, q, id); err != nil {
			return err
		}
		err := affected(q.UpdateCredentials(ctx, db.UpdateCredentialsParams{Uuid: uuid.NewString(), SubscribeToken: token, ID: id}))
		if err != nil || !unbind {
			return err
		}
		return unbindTelegram(ctx, q, id)
	})
}

// hashWait 是等待哈希名额的上限，避免大量登录请求排队时正常用户无限等待。
const hashWait = 3 * time.Second

func (a *Accounts) acquireHashSlot(ctx context.Context) (release func(), err error) {
	timeout := time.NewTimer(hashWait)
	defer timeout.Stop()
	select {
	case a.hashSlots <- struct{}{}:
		return func() { <-a.hashSlots }, nil
	case <-timeout.C:
		return nil, httpx.ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (a *Accounts) compare(ctx context.Context, hash []byte, password string) (bool, error) {
	release, err := a.acquireHashSlot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	return bcrypt.CompareHashAndPassword(hash, []byte(password)) == nil, nil
}

func (a *Accounts) hash(ctx context.Context, password string) (string, error) {
	if err := validatePassword(password); err != nil {
		return "", err
	}
	release, err := a.acquireHashSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

// validatePassword 的上限来自 bcrypt：它只处理前 72 字节。
func validatePassword(password string) error {
	if len(password) < 8 || len(password) > 72 {
		return httpx.Invalid("密码长度应为 8 到 72 字节")
	}
	return nil
}

const maxEmailLength = 254

// normalizeEmail 返回邮箱的唯一写法：小写，域名中的非 ASCII 字符转为 punycode。@ 前不支持非 ASCII 字符。
func normalizeEmail(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if at := strings.LastIndexByte(s, '@'); at >= 0 && len(s) <= maxEmailLength {
		s = s[:at+1] + asciiDomain(s[at+1:])
	}
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || len(s) > maxEmailLength || !isVisibleASCII(s) {
		return "", httpx.Invalid("邮箱格式不正确")
	}
	return s, nil
}

// asciiDomain 把国际化域名转为 punycode，不正确的域名原样返回，由调用方校验。
func asciiDomain(domain string) string {
	if isVisibleASCII(domain) {
		return domain
	}
	if ascii, err := idna.Lookup.ToASCII(domain); err == nil {
		return ascii
	}
	return domain
}

func isVisibleASCII(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// maxExpiryYear 使到期时间加上时区偏移后仍在数据库 DATETIME 的范围内。
const maxExpiryYear = 9998

// normalizeExpiry 截到整秒，与数据库列的精度一致。
func normalizeExpiry(t *time.Time) (*time.Time, error) {
	if t == nil {
		return nil, nil
	}
	v := t.UTC().Truncate(time.Second)
	if v.Year() < 2000 || v.Year() > maxExpiryYear {
		return nil, httpx.Invalid("到期时间不正确")
	}
	return &v, nil
}

const (
	maxTraffic = 1 << 60
	// maxNote 是重置原因、余额变动备注的最大字符数
	maxNote = 255
)

func validatePercent(label httpx.Term, percent *int32) error {
	if percent != nil && (*percent < 0 || *percent > 100) {
		return httpx.Invalidf("%s应在 %d 到 %d 之间", label, 0, 100)
	}
	return nil
}

func normalizeRemarks(s *string) error {
	const maxRemarks = 500
	if *s = strings.TrimSpace(*s); utf8.RuneCountInString(*s) > maxRemarks {
		return httpx.Invalidf("备注不能超过 %d 个字符", maxRemarks)
	}
	return nil
}

func validateLimits(traffic int64, speed, device *int32) error {
	if traffic < 0 || traffic > maxTraffic {
		return httpx.Invalid("流量额度不正确")
	}
	if speed != nil && (*speed < 1 || *speed > 1_000_000) {
		return httpx.Invalid("限速应在 1 到 1000000 Mbps 之间")
	}
	if device != nil && (*device < 1 || *device > 10_000) {
		return httpx.Invalid("设备数应在 1 到 10000 之间")
	}
	return nil
}

// PlanName 返回用户的套餐名称，没有套餐时为空。
func (a *Accounts) PlanName(ctx context.Context, user *db.User) (string, error) {
	if user.PlanID == nil {
		return "", nil
	}
	plan, err := a.store.PlanByID(ctx, *user.PlanID)
	return plan.Name, err
}

func newSubscribeToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func missingPlan(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.Invalid("套餐不存在")
	}
	return err
}

func notFound(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrNotFound
	}
	return err
}

// affected 把没有匹配到记录的写操作转成 404。
func affected(n int64, err error) error {
	if err == nil && n == 0 {
		return httpx.ErrNotFound
	}
	return err
}
