package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

const telegramBindTTL = 10 * time.Minute

// Telegram 绑定账号，并处理发给机器人的消息和入群申请。
type Telegram struct {
	store    *store.Store
	settings *SettingsStore
	bot      *TelegramBot
	tickets  *Tickets
	mailer   *Mailer
	// bindCodes 以用户 ID 为键，chats 以聊天或申请入群的账号为键
	bindCodes, chats *ratelimit.Limiter
}

func NewTelegram(s *store.Store, settings *SettingsStore, bot *TelegramBot, tickets *Tickets, mailer *Mailer) *Telegram {
	return &Telegram{
		store: s, settings: settings, bot: bot, tickets: tickets, mailer: mailer,
		bindCodes: ratelimit.New(30, 15*time.Minute), chats: ratelimit.New(30, time.Minute),
	}
}

// TelegramBinding 是打开机器人并绑定账号的一次性链接。
type TelegramBinding struct {
	URL       string
	Code      string
	ExpiresAt time.Time
}

// CreateBinding 为 actor 的账号生成绑定码，之前生成的失效。
func (t *Telegram) CreateBinding(ctx context.Context, actor Actor) (*TelegramBinding, error) {
	username := t.bot.Username()
	if username == "" {
		return nil, httpx.Conflict("Telegram 机器人暂未开放")
	}
	if !t.bindCodes.Take(strconv.FormatInt(actor.UserID, 10)) {
		return nil, httpx.ErrRateLimited
	}
	code, expires := rand.Text(), time.Now().UTC().Add(telegramBindTTL).Truncate(time.Second)
	hash := sha256.Sum256([]byte(code))
	err := t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		user, err := actor.lock(ctx, q, actor.UserID)
		if err != nil {
			return err
		}
		if user.TelegramID != nil {
			return httpx.Conflict("已绑定 Telegram 账号，请先解除绑定")
		}
		return q.SaveTelegramBindCode(ctx, db.SaveTelegramBindCodeParams{UserID: user.ID, CodeHash: hash[:], ExpiresAt: expires})
	})
	return &TelegramBinding{"https://t.me/" + url.PathEscape(username) + "?start=" + code, code, expires}, err
}

type telegramUser struct {
	ID int64 `json:"id"`
}

type telegramChat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type telegramIncoming struct {
	MessageID int64         `json:"message_id"`
	From      *telegramUser `json:"from"`
	Chat      telegramChat  `json:"chat"`
	Text      string        `json:"text"`
	ReplyTo   *struct {
		MessageID int64 `json:"message_id"`
	} `json:"reply_to_message"`
}

// private 判断是否为本人与机器人的私聊，涉及个人信息的操作只在此时响应。
func (m *telegramIncoming) private() bool {
	return m.Chat.Type == "private" && m.From != nil && m.From.ID == m.Chat.ID
}

func (m *telegramIncoming) group() bool { return m.Chat.Type == "group" || m.Chat.Type == "supergroup" }

// command 拆分命令和参数。不是命令，或指明发给其他机器人时 name 为空。
func (m *telegramIncoming) command(username string) (name, arg string) {
	fields := strings.Fields(m.Text)
	if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
		return "", ""
	}
	name, target, addressed := strings.Cut(fields[0][1:], "@")
	if addressed && !strings.EqualFold(target, username) {
		return "", ""
	}
	if len(fields) > 1 {
		arg = fields[1]
	}
	return strings.ToLower(name), arg
}

type telegramJoinRequest struct {
	Chat telegramChat `json:"chat"`
	From telegramUser `json:"from"`
}

type telegramUpdate struct {
	ID      int64                `json:"update_id"`
	Message *telegramIncoming    `json:"message"`
	Join    *telegramJoinRequest `json:"chat_join_request"`
}

// telegramRefusal 是直接回复给对方的失败原因。
type telegramRefusal string

func (r telegramRefusal) Error() string { return string(r) }

const telegramBadCode = telegramRefusal("绑定码无效或已过期，请在网站上重新生成。")

// Receive 处理一个 update，只读写数据库，发送消息等请求加入任务队列。返回错误时 Telegram 会重新投递。
func (t *Telegram) Receive(ctx context.Context, body io.Reader) error {
	bot := t.bot.active()
	if bot == nil {
		return nil
	}
	var u telegramUpdate
	if err := json.NewDecoder(body).Decode(&u); err != nil {
		// 重新投递仍会失败，并挡住后面的 update
		slog.WarnContext(ctx, "忽略无法识别的 Telegram update", "err", err)
		return nil
	}
	switch {
	case u.Message != nil:
		return t.receiveMessage(ctx, bot, u.ID, u.Message)
	case u.Join != nil:
		return t.receiveJoin(ctx, bot, u.ID, u.Join)
	}
	return nil
}

// once 在事务内执行 fn，重复投递的 update 不再执行。
func (t *Telegram) once(ctx context.Context, bot *db.TelegramBotRow, update int64, fn func(q *db.Queries) error) error {
	return t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		err := q.CreateTelegramUpdate(ctx, db.CreateTelegramUpdateParams{BotID: bot.BotID, UpdateID: update})
		if store.IsDuplicate(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return fn(q)
	})
}

func (t *Telegram) receiveMessage(ctx context.Context, bot *db.TelegramBotRow, update int64, m *telegramIncoming) error {
	name, arg := m.command(bot.Username)
	var handle func(q *db.Queries) (string, error)
	switch {
	case m.private() && (m.Text != "" || m.ReplyTo != nil):
		handle = func(q *db.Queries) (string, error) { return t.answerPrivate(ctx, q, bot, m, name, arg) }
	case m.group() && name != "":
		text := t.groupAnswer(name, m.Chat.ID)
		if text == "" {
			return nil
		}
		handle = func(*db.Queries) (string, error) { return text, nil }
	default:
		return nil
	}
	// 管理员短时间内回复很多工单时也不能丢弃
	answers, err := t.answersTicket(ctx, bot, m)
	if err != nil {
		return err
	}
	if !answers && !t.chats.Take(strconv.FormatInt(m.Chat.ID, 10)) {
		return nil
	}
	reply := func(q *db.Queries, text string) error {
		if text == "" {
			return nil
		}
		return t.bot.send(ctx, q, telegramMessage{ChatID: m.Chat.ID, Text: text, ReplyTo: m.MessageID})
	}
	err = t.once(ctx, bot, update, func(q *db.Queries) error {
		text, err := handle(q)
		if err != nil {
			return err
		}
		return reply(q, text)
	})
	// 失败的操作整体回滚，再单独回复原因
	refusal, ok := errors.AsType[telegramRefusal](err)
	if e, isHTTP := errors.AsType[*httpx.Error](err); isHTTP {
		refusal, ok = telegramRefusal(e.Message()), true
	}
	if ok {
		return t.once(ctx, bot, update, func(q *db.Queries) error { return reply(q, string(refusal)) })
	}
	return err
}

// answersTicket 判断是否为管理员在私聊中对工单通知的回复。
func (t *Telegram) answersTicket(ctx context.Context, bot *db.TelegramBotRow, m *telegramIncoming) (bool, error) {
	if !m.private() || m.ReplyTo == nil {
		return false, nil
	}
	user, err := t.store.UserByTelegramID(ctx, &m.From.ID)
	if err != nil || !user.IsAdmin || user.Banned {
		return false, ignoreNoRows(err)
	}
	_, err = t.store.TelegramTicketOf(ctx, db.TelegramTicketOfParams{BotID: bot.BotID, ChatID: m.Chat.ID, MessageID: m.ReplyTo.MessageID})
	return err == nil, ignoreNoRows(err)
}

func (t *Telegram) groupAnswer(name string, chatID int64) string {
	switch name {
	case "start":
		// 群组 ID 用于在后台设置入群审批
		return fmt.Sprintf("%s\n\n请在私聊中使用。群组 ID：%d", t.settings.Get().Telegram.WelcomeText, chatID)
	case "bind", "traffic", "getlatesturl", "unbind":
		return "请在私聊中使用这个命令。"
	default:
		return ""
	}
}

// answerPrivate 处理私聊消息，返回回复的内容，空串表示不回复。
func (t *Telegram) answerPrivate(ctx context.Context, q *db.Queries, bot *db.TelegramBotRow, m *telegramIncoming, name, arg string) (string, error) {
	var user *db.User
	switch row, err := q.UserByTelegramID(ctx, &m.From.ID); {
	case err == nil:
		user = &row
	case !errors.Is(err, sql.ErrNoRows):
		return "", err
	}
	if user != nil && user.Banned {
		return "账号已被封禁。", nil
	}
	if m.ReplyTo != nil {
		ticketID, err := q.TelegramTicketOf(ctx, db.TelegramTicketOfParams{BotID: bot.BotID, ChatID: m.Chat.ID, MessageID: m.ReplyTo.MessageID})
		if err == nil {
			return t.answerTicket(ctx, q, user, ticketID, m.Text)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if name == "" && user != nil && user.IsAdmin {
			return "这条消息没有对应的工单，没有发送回复。", nil
		}
	}
	settings := t.settings.Get()
	if (name == "start" || name == "bind") && arg != "" {
		return t.bind(ctx, q, user, m.From.ID, arg)
	}
	switch name {
	case "start":
		account := t.unboundHint()
		if user != nil {
			account = "已绑定账号：" + user.Email
		}
		return settings.Telegram.WelcomeText + "\n\n" + account + "\n\n" + settings.Telegram.HelpText, nil
	case "bind":
		if user != nil {
			return "已绑定账号：" + user.Email, nil
		}
		return t.unboundHint(), nil
	case "traffic", "getlatesturl", "unbind":
		if user == nil {
			return t.unboundHint(), nil
		}
	default:
		if m.Text == "" {
			return "", nil
		}
		return settings.Telegram.HelpText, nil
	}
	switch name {
	case "traffic":
		return trafficReport(user), nil
	case "getlatesturl":
		return "", t.bot.send(ctx, q, telegramMessage{ChatID: m.Chat.ID, ReplyTo: m.MessageID, SubscribeURL: true})
	default:
		return "已解除与 " + user.Email + " 的绑定。", unbindTelegram(ctx, q, user.ID)
	}
}

func (t *Telegram) unboundHint() string {
	hint := "还没有绑定账号，请登录网站，在“账号”页绑定 Telegram。"
	if site := t.settings.Get().Site.SiteURL; site != "" {
		hint += "\n" + site + "/account"
	}
	return hint
}

func trafficReport(u *db.User) string {
	if u.PlanID == nil {
		return "尚未购买套餐。"
	}
	used, percent := u.Upload+u.Download, 100.0
	if u.TrafficLimit > 0 {
		percent = float64(used) / float64(u.TrafficLimit) * 100
	}
	return fmt.Sprintf("已用流量：%s\n总流量：%s\n剩余流量：%s\n使用率：%.2f%%",
		mailBytes(used), mailBytes(u.TrafficLimit), mailBytes(max(0, u.TrafficLimit-used)), percent)
}

// bind 用绑定码把 Telegram 账号 telegramID 绑定到生成它的用户，bound 是这个 Telegram 账号已绑定的用户。
func (t *Telegram) bind(ctx context.Context, q *db.Queries, bound *db.User, telegramID int64, code string) (string, error) {
	if bound != nil {
		return "", telegramRefusal("这个 Telegram 账号已绑定 " + bound.Email + "，更换前请先发送 /unbind 解除绑定。")
	}
	hash := sha256.Sum256([]byte(code))
	id, err := q.TelegramBindCodeUser(ctx, db.TelegramBindCodeUserParams{CodeHash: hash[:], Now: time.Now().UTC()})
	if errors.Is(err, sql.ErrNoRows) {
		return "", telegramBadCode
	}
	if err != nil {
		return "", err
	}
	user, err := q.LockUser(ctx, id)
	if err != nil {
		return "", err
	}
	// 等待锁期间绑定码可能已被使用
	n, err := q.ConsumeTelegramBindCode(ctx, db.ConsumeTelegramBindCodeParams{UserID: id, CodeHash: hash[:]})
	if err != nil {
		return "", err
	}
	if n == 0 || user.Banned || user.TelegramID != nil {
		return "", telegramBadCode
	}
	err = q.BindTelegram(ctx, db.BindTelegramParams{TelegramID: &telegramID, ID: id})
	if store.IsDuplicate(err) {
		return "", telegramRefusal("这个 Telegram 账号刚刚绑定了其他账号。")
	}
	if err != nil {
		return "", err
	}
	content := fmt.Sprintf("你的账号已绑定 Telegram 账号（ID：%d），在 Telegram 中可以查看流量和订阅地址。\n\n"+
		"如果不是你本人操作，请立即登录网站，在“账号”页解除绑定，然后修改密码并重置订阅。", telegramID)
	if site := t.settings.Get().Site.SiteURL; site != "" {
		content += "\n" + site + "/account"
	}
	return "已绑定账号：" + MaskEmails(user.Email) + "\n\n不是你的账号？发送 /unbind 解除绑定。",
		t.mailer.Send(ctx, q, Mail{Template: MailNotify, To: user.Email, Vars: map[string]string{"subject": "账号已绑定 Telegram", "content": content}})
}

// answerTicket 以客服身份回复工单，只允许仍是管理员的绑定用户操作。user 为 nil 表示没有绑定。
func (t *Telegram) answerTicket(ctx context.Context, q *db.Queries, user *db.User, id int64, text string) (string, error) {
	if user == nil || !user.IsAdmin || user.Banned {
		return "", telegramRefusal("没有权限回复工单。")
	}
	if text == "" {
		return "", telegramRefusal("只能用文字回复工单。")
	}
	if err := t.tickets.Answer(ctx, q, id, text); err != nil {
		return "", err
	}
	// 与后台的回复相同，日志不包含正文
	err := q.CreateAdminLog(ctx, db.CreateAdminLogParams{
		AdminID: user.ID, AdminEmail: user.Email, Method: http.MethodPost, Route: "/tickets/:id/reply",
		Path: fmt.Sprintf("telegram:/tickets/%d/reply", id), Status: http.StatusOK,
	})
	return fmt.Sprintf("已回复工单 #%d。", id), err
}

// receiveJoin 按绑定和订阅状态答复入群申请，只处理后台设置的群组。
func (t *Telegram) receiveJoin(ctx context.Context, bot *db.TelegramBotRow, update int64, r *telegramJoinRequest) error {
	if !slices.Contains(t.settings.Get().Telegram.GroupIDs, strconv.FormatInt(r.Chat.ID, 10)) ||
		!t.chats.Take("join|"+strconv.FormatInt(r.From.ID, 10)) {
		return nil
	}
	return t.once(ctx, bot, update, func(q *db.Queries) error {
		user, err := q.UserByTelegramID(ctx, &r.From.ID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return t.bot.jobs.Enqueue(ctx, q, telegramJoinJob, telegramJoin{
			ChatID: r.Chat.ID, UserID: r.From.ID, Approve: err == nil && subscribed(&user), ExpiresAt: time.Now().UTC().Add(telegramExpiry),
		}, JobOptions{})
	})
}
