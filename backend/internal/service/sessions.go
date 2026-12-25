package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"goboard/internal/auth"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

const (
	sessionTTL = 7 * 24 * time.Hour
	// sessionTouchInterval 是更新最近活动时间的最小间隔，避免每个请求都写数据库
	sessionTouchInterval = 5 * time.Minute
)

// Client 是发起请求的设备。
type Client struct {
	IP, UserAgent string
}

// Session 是新建立的会话的凭据。
type Session struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// startSession 为已通过校验的用户建立会话。
func (a *Accounts) startSession(ctx context.Context, aud auth.Audience, user *db.User, client Client) (session *Session, err error) {
	err = a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		session, err = a.createSession(ctx, q, aud, user.ID, user.TokenVersion, client)
		return err
	})
	return session, err
}

// createSession 在事务内建立会话。version 是校验凭据时账号的 token_version，之后改过密码或被封禁时拒绝。
func (a *Accounts) createSession(ctx context.Context, q *db.Queries, aud auth.Audience, userID int64, version int32, client Client) (*Session, error) {
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(sessionTTL)
	n, err := q.MarkLogin(ctx, db.MarkLoginParams{Now: &now, ID: userID, TokenVersion: version})
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, httpx.ErrInvalidCredentials
	}
	id, err := q.CreateSession(ctx, db.CreateSessionParams{
		UserID: userID, Audience: string(aud), UserAgent: truncateRunes(client.UserAgent, 255), Ip: client.IP, Now: now, ExpiresAt: expiresAt,
	})
	if err != nil {
		return nil, err
	}
	token, err := a.tokens.Issue(aud, auth.Claims{AccountID: userID, SessionID: id, Version: version, ExpiresAt: expiresAt})
	return &Session{Token: token, ExpiresAt: expiresAt}, err
}

// Actor 是发起操作的会话。
type Actor struct {
	UserID, SessionID int64
}

// confirm 在事务内确认会话没有被注销，并使它在事务结束之前不会被注销。改密码、封禁、撤销管理员和退出其他设备
// 都会删除会话，不需要再检查账号的状态。在取得可能长时间等待的行锁之后调用，之后不能再锁定用户，与 revoke 的加锁顺序一致。
func (a Actor) confirm(ctx context.Context, q *db.Queries) error {
	_, err := q.ShareSession(ctx, db.ShareSessionParams{ID: a.SessionID, UserID: a.UserID})
	if errors.Is(err, sql.ErrNoRows) {
		return httpx.ErrUnauthorized
	}
	return err
}

// lock 锁定用户 id 并确认会话没有被注销，返回该用户。
func (a Actor) lock(ctx context.Context, q *db.Queries, id int64) (*db.User, error) {
	user, err := q.LockUser(ctx, id)
	if err != nil {
		return nil, notFound(err)
	}
	return &user, a.confirm(ctx, q)
}

// Claims 校验登录令牌的签名和有效期，不查询数据库。会话是否有效由 Verify 确认。
func (a *Accounts) Claims(aud auth.Audience, token string) (auth.Claims, error) {
	claims, err := a.tokens.Verify(aud, token)
	if err != nil {
		return claims, httpx.ErrUnauthorized
	}
	return claims, nil
}

// Verify 按数据库中的当前状态确认会话和账号仍可使用，返回账号。
func (a *Accounts) Verify(ctx context.Context, aud auth.Audience, claims auth.Claims, ip string) (*db.User, error) {
	now := time.Now().UTC().Truncate(time.Second)
	row, err := a.store.SessionUser(ctx, db.SessionUserParams{ID: claims.SessionID, Audience: string(aud), Now: now})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrUnauthorized
	}
	if err != nil {
		return nil, err
	}
	user := row.User
	if user.ID != claims.AccountID || user.Banned || user.TokenVersion != claims.Version || (aud == auth.AudienceAdmin && !user.IsAdmin) {
		return nil, httpx.ErrUnauthorized
	}
	if stale := now.Add(-sessionTouchInterval); row.LastSeenAt.Before(stale) {
		err := a.store.TouchSession(ctx, db.TouchSessionParams{Now: now, Ip: ip, ID: claims.SessionID, Stale: stale})
		// 客户端断开时请求随之取消，下次请求会再更新
		if err != nil && !errors.Is(err, context.Canceled) {
			slog.WarnContext(ctx, "更新会话活动时间失败", "err", err)
		}
	}
	return &user, nil
}

// Sessions 返回账号在一端的有效会话，最近活动的在前。
func (a *Accounts) Sessions(ctx context.Context, aud auth.Audience, userID int64) ([]db.ListSessionsRow, error) {
	return a.store.ListSessions(ctx, db.ListSessionsParams{UserID: userID, Audience: string(aud), Now: time.Now().UTC().Truncate(time.Second)})
}

// Logout 注销当前会话。
func (a *Accounts) Logout(ctx context.Context, aud auth.Audience, userID, current int64) error {
	return affected(a.store.DeleteSession(ctx, db.DeleteSessionParams{ID: current, UserID: userID, Audience: string(aud)}))
}

// RevokeSession 注销账号在一端的另一个会话。
func (a *Accounts) RevokeSession(ctx context.Context, aud auth.Audience, userID, id int64) error {
	return a.revoke(ctx, userID, func(q *db.Queries) error {
		return affected(q.DeleteSession(ctx, db.DeleteSessionParams{ID: id, UserID: userID, Audience: string(aud)}))
	})
}

// RevokeOtherSessions 注销账号在一端除 current 以外的全部会话。
func (a *Accounts) RevokeOtherSessions(ctx context.Context, aud auth.Audience, userID, current int64) error {
	return a.revoke(ctx, userID, func(q *db.Queries) error {
		return q.DeleteOtherSessions(ctx, db.DeleteOtherSessionsParams{UserID: userID, Audience: string(aud), ID: current})
	})
}

// UserSessions 返回账号在两端的有效会话，供管理员查看。
func (a *Accounts) UserSessions(ctx context.Context, userID int64) ([]db.ListUserSessionsRow, error) {
	return a.store.ListUserSessions(ctx, db.ListUserSessionsParams{UserID: userID, Now: time.Now().UTC().Truncate(time.Second)})
}

// RevokeUserSession 由管理员注销账号的一个会话。
func (a *Accounts) RevokeUserSession(ctx context.Context, userID, id int64) error {
	return a.revoke(ctx, userID, func(q *db.Queries) error {
		return affected(q.DeleteSessionOfUser(ctx, db.DeleteSessionOfUserParams{ID: id, UserID: userID}))
	})
}

// RevokeUserSessions 由管理员注销账号的全部会话。
func (a *Accounts) RevokeUserSessions(ctx context.Context, userID int64) error {
	return a.revoke(ctx, userID, func(q *db.Queries) error { return q.DeleteUserSessions(ctx, userID) })
}

// revoke 注销会话并作废尚未使用的登录凭据，被注销的设备可能已经生成了登录链接。
// 先锁定用户，与正在用登录链接建立的会话互斥。
func (a *Accounts) revoke(ctx context.Context, userID int64, remove func(q *db.Queries) error) error {
	return a.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if _, err := q.LockUser(ctx, userID); err != nil {
			return notFound(err)
		}
		if err := remove(q); err != nil {
			return err
		}
		return discardCredentials(ctx, q, userID)
	})
}

// revokeLogins 注销账号在两端的全部会话，并作废尚未使用的登录凭据。
func revokeLogins(ctx context.Context, q *db.Queries, userID int64) error {
	if err := q.DeleteUserSessions(ctx, userID); err != nil {
		return err
	}
	return discardCredentials(ctx, q, userID)
}

// discardCredentials 作废尚未使用的登录链接、Telegram 绑定码和发到当前邮箱的验证码。
func discardCredentials(ctx context.Context, q *db.Queries, userID int64) error {
	if err := q.DeleteUserLoginTokens(ctx, userID); err != nil {
		return err
	}
	if err := q.DeleteTelegramBindCode(ctx, userID); err != nil {
		return err
	}
	return q.DeleteUserEmailCodes(ctx, userID)
}

// PurgeExpired 删除过期的会话、登录令牌和验证码。
func (a *Accounts) PurgeExpired(ctx context.Context) error {
	now := time.Now().UTC()
	for _, purge := range []func(context.Context, time.Time) (int64, error){
		a.store.PurgeSessions, a.store.PurgeLoginTokens, a.store.PurgeEmailCodes,
	} {
		if err := deleteInBatches(func() (int64, error) { return purge(ctx, now) }); err != nil {
			return err
		}
	}
	return nil
}
