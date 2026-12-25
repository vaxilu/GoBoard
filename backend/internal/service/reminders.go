package service

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"goboard/internal/store/db"
)

const (
	remindBatch = 100
	// remindSpan 是每次执行最多安排多长时间内的邮件，其余的留给下一次
	remindSpan = time.Hour
	// remindBefore 是到期前多久提醒
	remindBefore = 24 * time.Hour
	// remindJoined 是注册后多久才提醒。有效期一天的用户此后还有 14 小时，超过夜间的 12 小时，到期前一定有可以发送的时段
	remindJoined = 10 * time.Hour
	// 只在服务器时区的 9 点到 21 点之间发送，夜间不打扰用户
	remindFromHour, remindToHour = 9, 21
)

// Remind 给即将到期和流量用到 80% 的用户发送提醒，由定时任务调用。
// 每个到期时间、每个流量周期各提醒一次。有效期不足一天的短期试用和刚注册的用户不发到期提醒。
func (m *Mailer) Remind(ctx context.Context, now time.Time) error {
	if !m.settings.Get().Email.RemindEnabled || !m.Available() {
		return nil
	}
	local := now.Local()
	if local.Hour() < remindFromHour {
		return nil
	}
	night := time.Date(local.Year(), local.Month(), local.Day(), remindToHour, 0, 0, 0, time.Local)
	now = now.UTC().Truncate(time.Second)
	soon, joinedBefore := now.Add(remindBefore), now.Add(-remindJoined)
	var after int64
	sendAt := now
	for sendAt.Before(now.Add(remindSpan)) && sendAt.Before(night) {
		if congested, err := m.congested(ctx, m.store.Queries, time.Now()); err != nil || congested {
			return err
		}
		ids, err := m.store.RemindCandidates(ctx, db.RemindCandidatesParams{
			AfterID: after, Now: &now, Soon: &soon, JoinedBefore: joinedBefore, Limit: remindBatch,
		})
		if err != nil || len(ids) == 0 {
			return err
		}
		after = ids[len(ids)-1]
		next := sendAt
		err = m.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
			next = sendAt
			// 正被其他事务修改的用户留给下一轮
			users, err := q.LockRemindTargets(ctx, db.LockRemindTargetsParams{Now: &now, Soon: &soon, JoinedBefore: joinedBefore, Ids: ids})
			if err != nil {
				return err
			}
			for _, u := range users {
				if u.Expiring != 0 {
					if err := m.sendBulk(ctx, q, remindExpireMail(u), next); err != nil {
						return err
					}
					if err := q.MarkExpireReminded(ctx, u.User.ID); err != nil {
						return err
					}
					next = next.Add(bulkInterval)
				}
				if u.RunningOut != 0 {
					if err := m.sendBulk(ctx, q, remindTrafficMail(u), next); err != nil {
						return err
					}
					if err := q.MarkTrafficReminded(ctx, u.User.ID); err != nil {
						return err
					}
					next = next.Add(bulkInterval)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		sendAt = next
	}
	return nil
}

func remindExpireMail(u db.LockRemindTargetsRow) Mail {
	return Mail{Template: MailRemindExpire, To: u.User.Email, Vars: map[string]string{
		"plan": u.PlanName, "expired_at": mailTime(*u.User.ExpiredAt),
	}}
}

func remindTrafficMail(u db.LockRemindTargetsRow) Mail {
	used := u.User.Upload + u.User.Download
	percent := min(100, int64(float64(used)/float64(u.User.TrafficLimit)*100))
	return Mail{Template: MailRemindTraffic, To: u.User.Email, Vars: map[string]string{
		"plan": u.PlanName, "percent": strconv.FormatInt(percent, 10), "used": mailBytes(used), "limit": mailBytes(u.User.TrafficLimit),
	}}
}
