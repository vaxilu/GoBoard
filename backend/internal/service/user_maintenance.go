package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"goboard/internal/store/db"
)

// userReferences 是记录用户的“表.列”，在其中有记录的用户不清理。
// 付款流水和发起支付的记录只引用订单，由 orders.user_id 涵盖。
// 新增记录用户的表时必须加到这里，或加到 ignoredUserReferences，由 TestUserReferences 检查。
var userReferences = []string{
	"audit_log.user_id", "balance_log.user_id", "commission_log.user_id", "gift_card_usage.inviter_id", "gift_card_usage.user_id",
	"invite_code.user_id", "orders.inviter_id", "orders.user_id",
	"session.user_id", "stat_user.user_id", "telegram_bind_code.user_id", "ticket.user_id", "traffic_reset_log.user_id", "user.inviter_id", "withdrawal.user_id",
}

// ignoredUserReferences 中的记录不影响清理，随用户一起删除。
var ignoredUserReferences = []string{
	// 申请过登录链接，但没有登录
	"login_token.user_id",
}

// idleUsers 是注册超过 days 天、从未登录，且没有任何设置和记录的普通用户。封禁的用户保留，删除后可以重新注册。
func idleUsers(days int) sqlCondition {
	text := `user.created_at < NOW() - INTERVAL ? DAY AND user.last_login_at IS NULL AND user.is_admin = FALSE AND user.banned = FALSE
		AND user.plan_id IS NULL AND user.expired_at IS NULL AND user.traffic_limit = 0 AND user.speed_limit IS NULL AND user.device_limit IS NULL AND user.upload = 0 AND user.download = 0
		AND user.balance = 0 AND user.commission_balance = 0 AND user.discount IS NULL AND user.commission_mode = 'system'
		AND user.commission_rate IS NULL AND user.telegram_id IS NULL AND user.remarks = ''`
	for _, reference := range userReferences {
		table, column, _ := strings.Cut(reference, ".")
		text += fmt.Sprintf("\nAND NOT EXISTS (SELECT 1 FROM %s AS r WHERE r.%s = user.id)", table, column)
	}
	return sqlCondition{text, []any{days}}
}

// maintenanceBatch 是命令行维护操作每个事务处理的用户数。
const maintenanceBatch = 200

// Idle 返回注册超过 days 天且可以清理的用户的 ID，以及前几个用户遮盖后的邮箱。
func (u *Users) Idle(ctx context.Context, days int) (ids []int64, examples []string, err error) {
	if ids, err = u.ids(ctx, idleUsers(days)); err != nil {
		return nil, nil, err
	}
	for _, id := range ids[:min(len(ids), 5)] {
		var email string
		if err := u.store.DB.QueryRowContext(ctx, "SELECT email FROM user WHERE id = ?", id).Scan(&email); err != nil {
			return nil, nil, err
		}
		examples = append(examples, MaskEmails(email))
	}
	return ids, examples, nil
}

// DeleteIdle 分批删除 ids 中仍然符合清理条件的用户，返回删除的数量。
func (u *Users) DeleteIdle(ctx context.Context, days int, ids []int64) (deleted int, err error) {
	for chunk := range slices.Chunk(ids, maintenanceBatch) {
		var n int
		err := u.store.Tx(ctx, func(tx *sql.Tx, q *db.Queries) error {
			users, err := q.LockUsers(ctx, chunk)
			if err != nil {
				return err
			}
			// 锁定后再检查：列出之后用户可能已经登录或下单
			where := joinConditions("AND", []sqlCondition{userIDsIn(chunk), idleUsers(days)})
			idle, err := queryIDs(ctx, tx, "SELECT user.id FROM user WHERE "+where.text, where.args...)
			if err != nil {
				return err
			}
			users = slices.DeleteFunc(users, func(user db.User) bool { return !slices.Contains(idle, user.ID) })
			n, err = deleteUsers(ctx, q, users)
			return err
		})
		if err != nil {
			return deleted, err
		}
		deleted += n
	}
	return deleted, nil
}

// After 返回 ID 大于 after 的全部用户的 ID，从小到大。
func (u *Users) After(ctx context.Context, after int64) ([]int64, error) {
	return u.ids(ctx, sqlCondition{"user.id > ?", []any{after}})
}

// ResetCredentials 分批更换用户的订阅令牌和 UUID，返回已处理的数量。
func (u *Users) ResetCredentials(ctx context.Context, ids []int64) (done int, err error) {
	for chunk := range slices.Chunk(ids, maintenanceBatch) {
		users := make([]db.User, len(chunk))
		for i, id := range chunk {
			users[i].ID = id
		}
		err := u.store.Tx(ctx, func(tx *sql.Tx, _ *db.Queries) error { return resetCredentials(ctx, tx, users) })
		if err != nil {
			return done, err
		}
		done += len(chunk)
	}
	return done, nil
}
