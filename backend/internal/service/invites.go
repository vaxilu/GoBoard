package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Invites 管理用户的邀请码。
type Invites struct {
	store    *store.Store
	settings *SettingsStore
	// visitors 限制每个访客能增加的访问次数，visits 使同一访客一小时内对同一邀请码只计一次
	visitors *ratelimit.Visitors
	visits   *ratelimit.Limiter
}

func NewInvites(s *store.Store, settings *SettingsStore) *Invites {
	return &Invites{
		store: s, settings: settings,
		visitors: ratelimit.NewVisitors(30, 300, time.Hour), visits: ratelimit.New(1, time.Hour),
	}
}

// inviteCodeLength 个 base32 字符共 50 位随机数，无法逐个猜测
const inviteCodeLength = 10

// maxInviteCodeLength 是数据库列的长度，从旧面板导入的邀请码长度不同
const maxInviteCodeLength = 32

// normalizeInviteCode 整理用户填写的邀请码，不可能存在的返回空串，其中非 ASCII 字符会触发数据库的字符集冲突。
func normalizeInviteCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	if len(code) > maxInviteCodeLength || !isVisibleASCII(code) {
		return ""
	}
	return code
}

// Generate 为用户生成一个邀请码。
func (i *Invites) Generate(ctx context.Context, userID int64) error {
	return i.store.TxReadCommitted(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return notFound(err)
		}
		count, err := q.CountAvailableInviteCodes(ctx, userID)
		if err != nil {
			return err
		}
		if count >= int64(i.settings.Get().Invite.CodeLimit) {
			return httpx.Conflict("邀请码数量已达上限")
		}
		return q.CreateInviteCode(ctx, db.CreateInviteCodeParams{UserID: userID, Code: rand.Text()[:inviteCodeLength]})
	})
}

// Visit 记录一次邀请链接的访问。邀请码是否存在、是否计数都返回成功，不能借此试探邀请码。
func (i *Invites) Visit(ctx context.Context, code, ip string) error {
	code = normalizeInviteCode(code)
	if code == "" || !i.visitors.Take(ip) || !i.visits.Take(ratelimit.IPKey(ip)+"|"+code) {
		return nil
	}
	return i.store.CountInviteVisit(ctx, code)
}

// InviteOverview 是用户的邀请码和佣金统计，金额单位为分。
type InviteOverview struct {
	// Codes 中可用的在前，已使用的在后
	Codes     []db.ListInviteCodesRow
	Reusable  bool
	CodeLimit int32
	Invitees  int64
	Earned    int64
	// Pending 是已完成的订单中尚未发放的佣金，按当前的分销比例计算
	Pending int64
	// Percent、FirstOnly 是直接邀请的用户下单时的规则
	Percent   int32
	FirstOnly bool
	HoldDays  int
	// AutoConfirm 为假时由管理员审核后发放
	AutoConfirm bool
	// Withdrawing 表示有待审核的提现
	Withdrawing bool
}

// maxListedCodes 等于 CodeLimit 的上限，可用的邀请码总能全部返回
const maxListedCodes = 1000

func (i *Invites) Overview(ctx context.Context, user *db.User) (out InviteOverview, err error) {
	settings := i.settings.Get().Invite
	out.CodeLimit, out.Reusable = settings.CodeLimit, settings.CodeReusable
	out.HoldDays, out.AutoConfirm = commissionHoldDays, settings.CommissionAutoConfirm
	out.Percent, out.FirstOnly = settings.commissionRule(user)
	if out.Codes, err = i.store.ListInviteCodes(ctx, db.ListInviteCodesParams{UserID: user.ID, Limit: maxListedCodes}); err != nil {
		return out, err
	}
	if out.Invitees, err = i.store.CountInvitees(ctx, &user.ID); err != nil {
		return out, err
	}
	if out.Earned, err = i.store.EarnedCommission(ctx, &user.ID); err != nil {
		return out, err
	}
	if out.Withdrawing, err = i.store.HasPendingWithdrawal(ctx, &user.ID); err != nil {
		return out, err
	}
	var percents [3]int64
	for level, percent := range settings.shares() {
		percents[level] = int64(percent)
	}
	out.Pending, err = i.store.PendingCommission(ctx, db.PendingCommissionParams{
		UserID: &user.ID, PercentL1: percents[0], PercentL2: percents[1], PercentL3: percents[2],
	})
	return out, err
}

// invite 是注册时使用的邀请码，零值表示没有邀请人。
type invite struct {
	id        int64
	inviterID *int64
	reusable  bool
}

// findInvite 查找注册时填写的邀请码。不强制邀请时，无效的邀请码视为没有填写。
func findInvite(ctx context.Context, q *db.Queries, code string, settings InviteSettings) (invite, error) {
	row, err := db.AvailableInviteRow{}, sql.ErrNoRows
	if code = normalizeInviteCode(code); code != "" {
		row, err = q.AvailableInvite(ctx, code)
	}
	if errors.Is(err, sql.ErrNoRows) {
		if settings.InviteRequired {
			return invite{}, httpx.Invalid("邀请码不正确")
		}
		return invite{}, nil
	}
	return invite{row.ID, &row.UserID, settings.CodeReusable}, err
}

// redeem 在新用户保存后核销一次性邀请码：保存用户会锁定套餐和邀请人，邀请码在它们之后锁定。
// 邀请码刚被别人用掉时重新执行整个事务，按无效的邀请码处理。
func (i invite) redeem(ctx context.Context, q *db.Queries) error {
	if i.inviterID == nil || i.reusable {
		return nil
	}
	n, err := q.UseInviteCode(ctx, i.id)
	if err == nil && n == 0 {
		return store.ErrRetry
	}
	return err
}
