package service

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"goboard/internal/online"
	"goboard/internal/pay"
	"goboard/internal/store/db"
)

const (
	// serverOfflineAfter 是节点没有请求多久后通知管理员
	serverOfflineAfter = 30 * time.Minute
	// maxListedServers 是一条通知最多列出的节点数
	maxListedServers = 30
)

// notifyAdmins 发给全部已绑定且未封禁的管理员，返回人数。
func (b *TelegramBot) notifyAdmins(ctx context.Context, q *db.Queries, text string, ticketID int64) (int, error) {
	admins, err := q.TelegramAdmins(ctx)
	if err != nil {
		return 0, err
	}
	for _, id := range admins {
		if err := b.send(ctx, q, telegramMessage{ChatID: *id, Text: text, TicketID: ticketID, ForAdmin: true}); err != nil {
			return 0, err
		}
	}
	return len(admins), nil
}

func (l TicketLevel) label() string {
	switch l {
	case TicketLow:
		return "低"
	case TicketMedium:
		return "中"
	case TicketHigh:
		return "高"
	default:
		panic("未知工单级别：" + string(l))
	}
}

// notifyTicket 在 q 所属的事务内把用户的消息通知管理员，title 说明是新工单还是回复。
func (b *TelegramBot) notifyTicket(ctx context.Context, q *db.Queries, title string, ticket db.Ticket, content string) error {
	settings := b.settings.Get()
	if b.active() == nil || !settings.Telegram.TicketNotifyEnabled {
		return nil
	}
	user, err := q.UserByID(ctx, ticket.UserID)
	if err != nil {
		return err
	}
	plan := "无"
	if user.PlanID != nil {
		row, err := q.PlanByID(ctx, *user.PlanID)
		if err != nil {
			return err
		}
		plan = row.Name
	}
	expires := "长期有效"
	if user.ExpiredAt != nil {
		expires = user.ExpiredAt.Local().Format("2006-01-02 15:04")
	}
	money := func(cents int64) string { return settings.Site.CurrencySymbol + csvMoney(cents) }
	// 正文放在最后，过长时只截断正文
	_, err = b.notifyAdmins(ctx, q, strings.Join([]string{
		fmt.Sprintf("%s #%d（回复本消息即可作答）", title, ticket.ID),
		"主题：" + ticket.Subject,
		"级别：" + TicketLevel(ticket.Level).label(),
		"邮箱：" + user.Email,
		"套餐：" + plan,
		"到期：" + expires,
		fmt.Sprintf("流量：剩余 %s，共 %s", mailBytes(max(0, user.TrafficLimit-user.Upload-user.Download)), mailBytes(user.TrafficLimit)),
		fmt.Sprintf("已用：上传 %s，下载 %s", mailBytes(user.Upload), mailBytes(user.Download)),
		fmt.Sprintf("余额：%s，佣金：%s", money(user.Balance), money(user.CommissionBalance)),
		"", content,
	}, "\n"), ticket.ID)
	return err
}

// NotifyPayment 在 q 所属的事务内把在线收款通知管理员，由 Orders.OnPaymentReceived 调用。
func (b *TelegramBot) NotifyPayment(ctx context.Context, q *db.Queries, r PaymentReceived) error {
	settings := b.settings.Get()
	if b.active() == nil || !settings.Telegram.PaymentNotifyEnabled {
		return nil
	}
	gateway := r.Gateway
	if g := pay.Find(gateway); g != nil {
		gateway = string(g.Info().Name)
	}
	lines := []string{
		"收款 " + settings.Site.CurrencySymbol + csvMoney(r.Amount),
		"支付接口：" + gateway,
	}
	// 支付方式可能刚被删除，此时查不到名称，不能因此使入账失败
	names, err := q.PaymentNames(ctx, []int64{r.PaymentID})
	if err != nil {
		return err
	}
	for _, p := range names {
		lines = append(lines, "支付方式："+p.Name)
	}
	_, err = b.notifyAdmins(ctx, q, strings.Join(append(lines, "订单号："+r.OrderNo), "\n"), 0)
	return err
}

// CheckServers 通知管理员离线超过 serverOfflineAfter 的节点及其恢复，由定时任务调用。
// 同一次检查发现的节点合并成一条，每次离线只通知一次。
func (b *TelegramBot) CheckServers(ctx context.Context, now time.Time) error {
	if b.active() == nil || !b.settings.Get().Telegram.ServerNotifyEnabled {
		return b.store.ClearOfflineServers(ctx)
	}
	return b.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if err := q.ClearDisabledOfflineServers(ctx); err != nil {
			return err
		}
		servers, err := q.MonitoredServers(ctx)
		if err != nil {
			return err
		}
		var offline, recovered []db.MonitoredServersRow
		for _, s := range servers {
			info := b.tracker.Server(s.ID)
			// 在线状态只存内存，启动之前是否在线无从得知，从启动时开始计算
			since := b.startedAt
			for _, at := range []*time.Time{info.LastSeen, &s.CreatedAt} {
				if at != nil && at.After(since) {
					since = *at
				}
			}
			switch {
			case info.State != online.Offline && s.Notified:
				recovered = append(recovered, s)
			case info.State == online.Offline && !s.Notified && now.Sub(since) >= serverOfflineAfter:
				offline = append(offline, s)
			}
		}
		if err := b.notifyServers(ctx, q, "%d 个节点离线超过 30 分钟：", offline, q.MarkServerOffline); err != nil {
			return err
		}
		return b.notifyServers(ctx, q, "%d 个节点已恢复：", recovered, q.ClearServerOffline)
	})
}

// notifyServers 合并通知并用 mark 记录每个节点。没有收件人时不记录，管理员绑定后仍能收到。
func (b *TelegramBot) notifyServers(ctx context.Context, q *db.Queries, title string, servers []db.MonitoredServersRow, mark func(context.Context, int64) error) error {
	if len(servers) == 0 {
		return nil
	}
	lines := []string{fmt.Sprintf(title, len(servers))}
	for i, s := range servers {
		if i == maxListedServers {
			lines = append(lines, fmt.Sprintf("……以及另外 %d 个", len(servers)-i))
			break
		}
		lines = append(lines, fmt.Sprintf("%s（%s）", s.Name, net.JoinHostPort(s.Host, strconv.Itoa(int(s.Port)))))
	}
	sent, err := b.notifyAdmins(ctx, q, strings.Join(lines, "\n"), 0)
	if err != nil || sent == 0 {
		return err
	}
	for _, s := range servers {
		if err := mark(ctx, s.ID); err != nil {
			return err
		}
	}
	return nil
}
