package service

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// TelegramWebhookPath 是接收 update 的路径，在用户端接口之下，反向代理不需要为它单独配置。
const TelegramWebhookPath = "/api/v1/user/telegram/webhook"

const (
	telegramSendJob    = "telegram.send"
	telegramJoinJob    = "telegram.join"
	telegramUnhookJob  = "telegram.unhook"
	telegramTimeout    = 10 * time.Second
	maxTelegramReply   = 1 << 20
	maxTelegramMessage = 4096
	// telegramPause 是连接失败后不再尝试发送的时间，避免等待超时占满任务队列
	telegramPause = 30 * time.Second
	// telegramRejectGrace 是设置 webhook 后忽略 401 的时间，切换密钥期间的请求可能带着旧密钥
	telegramRejectGrace = time.Minute
	// telegramInterval 是同一聊天排队的消息之间的间隔，Telegram 建议每秒不超过一条
	telegramInterval = time.Second
	// telegramExpiry 是消息因限频推迟的最长时间
	telegramExpiry = 24 * time.Hour
)

// TelegramBot 管理机器人的 webhook，并通过任务队列发送消息。
type TelegramBot struct {
	store    *store.Store
	settings *SettingsStore
	jobs     *Jobs
	tracker  *online.Tracker
	client   *http.Client
	// APIURL 是 Bot API 的地址
	APIURL string

	// registered 是已设置 webhook 的机器人，与 telegram_bot 表一致，没有时为 nil
	registered atomic.Pointer[db.TelegramBotRow]
	// mu 使设置和移除 webhook 依次进行，否则保存的密钥可能不是 Telegram 最后收到的
	mu sync.Mutex
	// pausedUntil 是连接失败后恢复发送的时间，Unix 毫秒
	pausedUntil atomic.Int64
	turns       telegramTurns
	// intruders 限制没有正确密钥的 webhook 请求
	intruders *ratelimit.Visitors
	startedAt time.Time
}

func NewTelegramBot(ctx context.Context, s *store.Store, settings *SettingsStore, jobs *Jobs, tracker *online.Tracker) (*TelegramBot, error) {
	b := &TelegramBot{
		store: s, settings: settings, jobs: jobs, tracker: tracker, APIURL: "https://api.telegram.org",
		client: &http.Client{Timeout: telegramTimeout, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
		intruders: ratelimit.NewVisitors(30, 300, time.Minute), turns: telegramTurns{chats: map[int64]telegramTurn{}}, startedAt: time.Now(),
	}
	row, err := s.TelegramBot(ctx)
	switch {
	case err == nil:
		b.registered.Store(&row)
	case !errors.Is(err, sql.ErrNoRows):
		return nil, err
	}
	jobs.Handle(telegramSendJob, b.deliver)
	jobs.Handle(telegramJoinJob, b.answerJoin)
	jobs.Handle(telegramUnhookJob, b.unhook)
	return b, nil
}

// active 返回正在使用的机器人。总开关关闭，或没有为当前的令牌设置 webhook 时为 nil，此时不响应命令，也不发送消息。
func (b *TelegramBot) active() *db.TelegramBotRow {
	s, bot := b.settings.Get().Telegram, b.registered.Load()
	if !s.BotEnabled || bot == nil || bot.Token != string(s.BotToken) {
		return nil
	}
	return bot
}

// Username 返回正在使用的机器人的用户名，没有时为空。
func (b *TelegramBot) Username() string {
	if bot := b.active(); bot != nil {
		return bot.Username
	}
	return ""
}

// Authenticate 校验 webhook 请求头中的密钥，没有确认是否生效的密钥同样接受。
func (b *TelegramBot) Authenticate(secret, ip string) error {
	matches := func(want string) bool {
		return want != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(want)) == 1
	}
	if bot := b.registered.Load(); bot != nil && (matches(bot.Secret) || matches(bot.NextSecret)) {
		return nil
	}
	if !b.intruders.Take(ip) {
		return httpx.ErrRateLimited
	}
	return httpx.ErrUnauthorized
}

// telegramError 是 Telegram 拒绝请求时的说明，不包含令牌。
type telegramError struct {
	method      string
	code        int
	description string
	retryAfter  int
}

func (e *telegramError) Error() string {
	return fmt.Sprintf("Telegram %s 返回 %d：%s", e.method, e.code, e.description)
}

// revoked 表示令牌已失效。
func (e *telegramError) revoked() bool {
	return e.code == http.StatusUnauthorized || e.code == http.StatusNotFound
}

// redactedError 是遮盖了令牌的错误。
type redactedError struct {
	error
	token string
}

func (e redactedError) Error() string {
	return strings.ReplaceAll(e.error.Error(), e.token, SecretMask)
}
func (e redactedError) Unwrap() error { return e.error }

// call 调用 Bot API。返回的错误不包含令牌。
func (b *TelegramBot) call[T any](ctx context.Context, token, method string, params any) (result T, err error) {
	defer func() {
		if e, ok := errors.AsType[*telegramError](err); ok {
			e.description = strings.ReplaceAll(e.description, token, SecretMask)
		} else if err != nil {
			err = redactedError{err, token}
		}
	}()
	body, err := json.Marshal(params)
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.APIURL+"/bot"+url.PathEscape(token)+"/"+method, bytes.NewReader(body))
	if err != nil {
		return result, errors.New("Telegram 的网址不正确")
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	var reply []byte
	if err == nil {
		defer resp.Body.Close()
		reply, err = io.ReadAll(io.LimitReader(resp.Body, maxTelegramReply))
	}
	if err != nil {
		// 调用方取消时不代表 Telegram 无法连接
		if ctx.Err() == nil {
			b.pausedUntil.Store(time.Now().Add(telegramPause).UnixMilli())
		}
		// url.Error 的文字带有网址
		if e, ok := errors.AsType[*url.Error](err); ok {
			err = e.Err
		}
		return result, fmt.Errorf("连接 Telegram 失败：%w", err)
	}
	b.pausedUntil.Store(0)
	var out struct {
		OK          bool            `json:"ok"`
		Result      json.RawMessage `json:"result"`
		Description string          `json:"description"`
		Parameters  struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	err = json.Unmarshal(reply, &out)
	if resp.StatusCode != http.StatusOK || err == nil && !out.OK {
		return result, &telegramError{method, resp.StatusCode, out.Description, out.Parameters.RetryAfter}
	}
	if err == nil {
		err = json.Unmarshal(out.Result, &result)
	}
	if err != nil {
		return result, fmt.Errorf("Telegram %s 的响应格式不正确：%w", method, err)
	}
	return result, nil
}

// explain 把调用失败的原因转换成给管理员看的说明。
func (b *TelegramBot) explain(ctx context.Context, err error) error {
	if e, ok := errors.AsType[*telegramError](err); ok {
		if e.revoked() {
			return httpx.Invalid("机器人令牌不正确或已失效")
		}
		return httpx.Invalidf("Telegram 拒绝了请求：%s", e.description)
	}
	slog.WarnContext(ctx, "调用 Telegram 失败", "err", err)
	return httpx.New(http.StatusServiceUnavailable, "telegram_unreachable", "无法连接 Telegram，请检查服务器网络后重试")
}

func (s *Settings) telegramWebhookURL() string {
	if origin := cmp.Or(s.Telegram.WebhookURL, s.Site.SiteURL); origin != "" {
		return origin + TelegramWebhookPath
	}
	return ""
}

// telegramCommands 是显示在私聊输入框旁的命令。
var telegramCommands = []map[string]string{
	{"command": "traffic", "description": "查看流量"},
	{"command": "getlatesturl", "description": "获取订阅地址"},
	{"command": "bind", "description": "使用绑定码绑定账号"},
	{"command": "unbind", "description": "解除绑定"},
	{"command": "start", "description": "显示帮助"},
}

// Register 为系统设置中的令牌设置 webhook 并注册命令，每次更换密钥。之前的机器人的 webhook 随后移除。
func (b *TelegramBot) Register(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	settings := b.settings.Get()
	if !settings.Telegram.BotEnabled {
		return httpx.Invalid("请先开启机器人并保存")
	}
	address := settings.telegramWebhookURL()
	if address == "" {
		return httpx.Invalid("请先设置用户端网址或 Webhook 网址")
	}
	token := string(settings.Telegram.BotToken)
	me, err := b.call[struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}](ctx, token, "getMe", struct{}{})
	if err != nil {
		return b.explain(ctx, err)
	}
	before := b.registered.Load()
	if before != nil && before.Token != token {
		before = nil
	}
	// 响应丢失时不知道 Telegram 使用哪个密钥，因此先保存新密钥，确认后才丢弃旧的。
	// 上次没有确认的密钥要沿用，换成别的会使 Telegram 可能正在使用的密钥失效
	bot := db.TelegramBotRow{BotID: me.ID, Token: token, Username: me.Username, NextSecret: rand.Text()}
	if before != nil {
		bot.Secret, bot.NextSecret, bot.RegisteredAt = before.Secret, cmp.Or(before.NextSecret, bot.NextSecret), before.RegisteredAt
	}
	// 从这里开始页面断开也要执行完
	ctx = context.WithoutCancel(ctx)
	if err := b.replace(ctx, &bot); err != nil {
		return err
	}
	if _, err := b.call[bool](ctx, token, "setWebhook", map[string]any{
		"url": address, "secret_token": bot.NextSecret, "allowed_updates": []string{"message", "chat_join_request"}, "max_connections": 10,
	}); err != nil {
		// 明确被拒绝时没有生效
		if e, ok := errors.AsType[*telegramError](err); ok && e.code < http.StatusInternalServerError {
			if err := b.save(ctx, b.store.Queries, before); err != nil {
				return err
			}
			b.registered.Store(before)
		}
		return b.explain(ctx, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	confirmed := bot
	confirmed.Secret, confirmed.NextSecret, confirmed.RegisteredAt = bot.NextSecret, "", &now
	if err := b.replace(ctx, &confirmed); err != nil {
		return err
	}
	if _, err := b.call[bool](ctx, token, "setMyCommands", map[string]any{
		"commands": telegramCommands, "scope": map[string]string{"type": "all_private_chats"},
	}); err != nil {
		slog.WarnContext(ctx, "注册 Telegram 命令失败", "err", err)
	}
	return nil
}

// replace 把已设置 webhook 的机器人换成 bot，nil 表示没有，并安排移除原机器人的 webhook。调用时必须持有 mu。
func (b *TelegramBot) replace(ctx context.Context, bot *db.TelegramBotRow) error {
	old := b.registered.Load()
	err := b.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		if old != nil && (bot == nil || old.Token != bot.Token) {
			if err := b.jobs.Enqueue(ctx, q, telegramUnhookJob, telegramUnhook{Secret(old.Token)}, JobOptions{}); err != nil {
				return err
			}
		}
		return b.save(ctx, q, bot)
	})
	if err == nil {
		b.registered.Store(bot)
	}
	return err
}

func (b *TelegramBot) save(ctx context.Context, q *db.Queries, bot *db.TelegramBotRow) error {
	if bot == nil {
		return q.DeleteTelegramBot(ctx)
	}
	return q.SaveTelegramBot(ctx, db.SaveTelegramBotParams(*bot))
}

// Retire 在令牌更换或清空后移除原机器人的 webhook，由定时任务调用。
func (b *TelegramBot) Retire(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if bot := b.registered.Load(); bot == nil || bot.Token == string(b.settings.Get().Telegram.BotToken) {
		return nil
	}
	return b.replace(ctx, nil)
}

type telegramUnhook struct {
	Token Secret `json:"token"`
}

func (b *TelegramBot) unhook(ctx context.Context, in telegramUnhook) error {
	if in.Token == "" {
		return Permanent(errors.New("令牌已清除，不能重试"))
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	// 重试期间又换回了这个令牌
	if bot := b.registered.Load(); bot != nil && bot.Token == string(in.Token) {
		return nil
	}
	_, err := b.call[bool](ctx, string(in.Token), "deleteWebhook", struct{}{})
	if e, ok := errors.AsType[*telegramError](err); ok && e.revoked() {
		return nil
	}
	return err
}

// TelegramStatus 是当前 webhook 的状态。
type TelegramStatus struct {
	// Registered 为假时其余字段为空
	Registered bool
	Username   string
	URL        string
	// Outdated 表示 Telegram 使用的网址与当前设置不同，需要重新设置
	Outdated bool
	// Rejected 表示设置一分钟后仍有 Telegram 的请求因密钥不正确被拒绝，需要重新设置
	Rejected bool
	// Pending 是等待 Telegram 投递的 update 数
	Pending int
	// LastError 是最近一次投递失败的原因，成功后不会清除
	LastError   string
	LastErrorAt *time.Time
	// Admins 是能收到通知的管理员数
	Admins int
}

func (b *TelegramBot) Status(ctx context.Context) (TelegramStatus, error) {
	settings, bot := b.settings.Get(), b.registered.Load()
	if bot == nil || bot.Token != string(settings.Telegram.BotToken) {
		return TelegramStatus{}, nil
	}
	info, err := b.call[struct {
		URL              string `json:"url"`
		Pending          int    `json:"pending_update_count"`
		LastErrorDate    int64  `json:"last_error_date"`
		LastErrorMessage string `json:"last_error_message"`
	}](ctx, bot.Token, "getWebhookInfo", struct{}{})
	if err != nil {
		return TelegramStatus{}, b.explain(ctx, err)
	}
	admins, err := b.store.TelegramAdmins(ctx)
	if err != nil {
		return TelegramStatus{}, err
	}
	out := TelegramStatus{
		Registered: true, Username: bot.Username, URL: info.URL, Outdated: info.URL != settings.telegramWebhookURL(),
		Pending: info.Pending, LastError: info.LastErrorMessage, Admins: len(admins),
	}
	if info.LastErrorDate != 0 {
		at := time.Unix(info.LastErrorDate, 0).UTC()
		out.LastErrorAt = &at
		out.Rejected = strings.Contains(info.LastErrorMessage, "401") && (bot.RegisteredAt == nil || at.After(bot.RegisteredAt.Add(telegramRejectGrace)))
	}
	return out, nil
}

// telegramMessage 是待发送的消息，内容为纯文本，不使用任何格式标记，因此用户输入不需要转义。
type telegramMessage struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
	// ReplyTo 是所回复的消息
	ReplyTo int64 `json:"reply_to,omitempty"`
	// TicketID 不为 0 时，管理员可以回复这条消息来回复工单
	TicketID int64 `json:"ticket_id,omitempty"`
	// ForAdmin 表示只发给管理员，发送时再次检查
	ForAdmin bool `json:"for_admin,omitempty"`
	// SubscribeURL 表示内容是对方的订阅地址，发送时才生成，不存入任务
	SubscribeURL bool `json:"subscribe_url,omitempty"`
	// ExpiresAt 之后不再发送
	ExpiresAt time.Time `json:"expires_at"`
}

// send 把消息加入任务队列，q 属于事务时随事务提交。
func (b *TelegramBot) send(ctx context.Context, q *db.Queries, m telegramMessage) error {
	m.Text, m.ExpiresAt = fitTelegram(m.Text), time.Now().UTC().Add(telegramExpiry)
	return b.jobs.Enqueue(ctx, q, telegramSendJob, m, JobOptions{})
}

// fitTelegram 截断过长的内容，长度按 UTF-16 计算。
func fitTelegram(s string) string {
	const ellipsis = "…"
	length, cut := 0, 0
	for i, r := range s {
		if length < maxTelegramMessage {
			cut = i
		}
		if length += utf16.RuneLen(r); length > maxTelegramMessage {
			return s[:cut] + ellipsis
		}
	}
	return s
}

var errTelegramPaused = errors.New("刚刚无法连接 Telegram，暂停发送")

func (b *TelegramBot) deliver(ctx context.Context, m telegramMessage) error {
	bot := b.active()
	if bot == nil || time.Now().After(m.ExpiresAt) {
		return nil
	}
	if m.ForAdmin || m.SubscribeURL {
		user, err := b.store.UserByTelegramID(ctx, &m.ChatID)
		if errors.Is(err, sql.ErrNoRows) || err == nil && (user.Banned || m.ForAdmin && !user.IsAdmin) {
			return nil
		}
		if err != nil {
			return err
		}
		if m.SubscribeURL {
			m.Text = cmp.Or(b.settings.Get().SubscribeURL(user.SubscribeToken), "站点没有设置网址，请在网站上复制订阅地址。")
		}
	}
	// 关闭链接预览，否则 Telegram 会访问订阅地址
	params := map[string]any{"chat_id": m.ChatID, "text": m.Text, "link_preview_options": map[string]bool{"is_disabled": true}}
	if m.ReplyTo != 0 {
		params["reply_parameters"] = map[string]any{"message_id": m.ReplyTo, "allow_sending_without_reply": true}
	}
	sent, err := b.callChat[struct {
		MessageID int64 `json:"message_id"`
	}](ctx, bot.Token, m.ChatID, "sendMessage", params)
	if err != nil || m.TicketID == 0 {
		return err
	}
	err = b.store.SaveTelegramTicketMessage(context.WithoutCancel(ctx), db.SaveTelegramTicketMessageParams{
		BotID: bot.BotID, ChatID: m.ChatID, MessageID: sent.MessageID, TicketID: m.TicketID,
	})
	if store.IsMissingReference(err) {
		return nil
	}
	return err
}

// callChat 在任务中调用发往 chat 的方法，同一聊天一次只调用一个。
// 还没有轮到或被限频时推迟任务，被拒绝时不再重试，其余由任务队列重试。
func (b *TelegramBot) callChat[T any](ctx context.Context, token string, chat int64, method string, params any) (T, error) {
	var out T
	if time.Now().UnixMilli() < b.pausedUntil.Load() {
		return out, errTelegramPaused
	}
	if at := b.turns.take(chat); !at.IsZero() {
		return out, Postpone(at)
	}
	defer b.turns.release(chat)
	out, err := b.call[T](ctx, token, method, params)
	e, ok := errors.AsType[*telegramError](err)
	switch {
	case !ok || e.code >= http.StatusInternalServerError:
		return out, err
	case e.code == http.StatusTooManyRequests:
		return out, Postpone(b.turns.limit(chat, time.Now().Add(time.Duration(max(e.retryAfter, 1))*time.Second)))
	default:
		return out, Permanent(err)
	}
}

// telegramTurns 使同一聊天一次只有一个任务在调用 Telegram，其余任务各自领取不同的执行时间，
// 不会一起到期占满任务队列。只存内存，重启后按任务中已保存的时间继续。
type telegramTurns struct {
	mu    sync.Mutex
	chats map[int64]telegramTurn
}

type telegramTurn struct {
	busy bool
	// ready 是限频结束的时间
	ready time.Time
	// next 是下一个可以领取的执行时间
	next time.Time
}

// take 占用 chat 并返回零值，完成后必须调用 release。不能占用时返回应推迟到的时间。
func (t *telegramTurns) take(chat int64) time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	now, turn := time.Now(), t.chats[chat]
	switch {
	case turn.ready.After(now):
		return t.reserve(chat, turn, turn.ready)
	case turn.busy:
		return t.reserve(chat, turn, now.Add(telegramInterval))
	}
	turn.busy = true
	t.chats[chat] = turn
	return time.Time{}
}

// limit 记录 chat 被限频到 ready，返回当前任务应推迟到的时间。
func (t *telegramTurns) limit(chat int64, ready time.Time) time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	turn := t.chats[chat]
	turn.ready = ready
	return t.reserve(chat, turn, ready)
}

// reserve 领取不早于 earliest 的执行时间，调用时必须持有锁。
func (t *telegramTurns) reserve(chat int64, turn telegramTurn, earliest time.Time) time.Time {
	at := earliest
	if turn.next.After(at) {
		at = turn.next
	}
	turn.next = at.Add(telegramInterval)
	t.chats[chat] = turn
	return at
}

func (t *telegramTurns) release(chat int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	turn := t.chats[chat]
	turn.busy = false
	t.chats[chat] = turn
	now := time.Now()
	maps.DeleteFunc(t.chats, func(_ int64, turn telegramTurn) bool {
		return !turn.busy && !turn.ready.After(now) && !turn.next.After(now)
	})
}

// telegramJoin 是对入群申请的答复。
type telegramJoin struct {
	ChatID    int64     `json:"chat_id"`
	UserID    int64     `json:"user_id"`
	Approve   bool      `json:"approve"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (b *TelegramBot) answerJoin(ctx context.Context, in telegramJoin) error {
	bot := b.active()
	if bot == nil || time.Now().After(in.ExpiresAt) {
		return nil
	}
	method := "declineChatJoinRequest"
	if in.Approve {
		method = "approveChatJoinRequest"
	}
	_, err := b.callChat[bool](ctx, bot.Token, in.ChatID, method, map[string]int64{"chat_id": in.ChatID, "user_id": in.UserID})
	return err
}

// Purge 删除过期的绑定码、2 天前的 update 编号和 90 天前的工单消息。Telegram 最多保留 update 24 小时。
func (b *TelegramBot) Purge(ctx context.Context) error {
	now := time.Now().UTC()
	return errors.Join(
		deleteInBatches(func() (int64, error) { return b.store.PurgeTelegramBindCodes(ctx, now) }),
		deleteInBatches(func() (int64, error) { return b.store.PurgeTelegramUpdates(ctx, now.AddDate(0, 0, -2)) }),
		deleteInBatches(func() (int64, error) { return b.store.PurgeTelegramTicketMessages(ctx, now.AddDate(0, 0, -90)) }),
	)
}
