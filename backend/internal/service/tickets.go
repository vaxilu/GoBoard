package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

type TicketStatus string

const (
	TicketOpen   TicketStatus = "open"
	TicketClosed TicketStatus = "closed"
)

func (s TicketStatus) valid() bool {
	switch s {
	case TicketOpen, TicketClosed:
		return true
	default:
		return false
	}
}

// TicketReplyStatus 由最后一条消息的发送人决定。
type TicketReplyStatus string

const (
	TicketWaiting TicketReplyStatus = "waiting"
	TicketReplied TicketReplyStatus = "replied"
)

func (s TicketReplyStatus) valid() bool {
	switch s {
	case TicketWaiting, TicketReplied:
		return true
	default:
		return false
	}
}

type TicketLevel string

const (
	TicketLow    TicketLevel = "low"
	TicketMedium TicketLevel = "medium"
	TicketHigh   TicketLevel = "high"
)

func (l TicketLevel) valid() bool {
	switch l {
	case TicketLow, TicketMedium, TicketHigh:
		return true
	default:
		return false
	}
}

const (
	maxTicketSubject = 120
	maxTicketContent = 5000
	// maxTicketMessages 限制用户能把一个工单写到多长，打开工单时一次读取全部消息
	maxTicketMessages = 500
	// ticketIdle 是客服回复后等待用户回复的时间，超过后自动关闭
	ticketIdle = 24 * time.Hour
	// ticketMailInterval 是给同一用户发送回复通知的最短间隔
	ticketMailInterval = 30 * time.Minute
)

// Tickets 管理工单。
type Tickets struct {
	store    *store.Store
	settings *SettingsStore
	mailer   *Mailer
	bot      *TelegramBot
	// 以用户 ID 为键
	creations, replies *ratelimit.Limiter
}

func NewTickets(s *store.Store, settings *SettingsStore, mailer *Mailer, bot *TelegramBot) *Tickets {
	return &Tickets{
		store: s, settings: settings, mailer: mailer, bot: bot,
		creations: ratelimit.New(10, time.Hour), replies: ratelimit.New(30, 10*time.Minute),
	}
}

type TicketInput struct {
	Subject string      `json:"subject"`
	Level   TicketLevel `json:"level"`
	Content string      `json:"content"`
}

func (in *TicketInput) normalize() error {
	if err := requireText("主题", &in.Subject, maxTicketSubject); err != nil {
		return err
	}
	if !in.Level.valid() {
		return httpx.Invalid("工单级别不正确")
	}
	return normalizeTicketContent(&in.Content)
}

// normalizeTicketContent 整理消息正文，只保留换行和制表符两种控制字符。
func normalizeTicketContent(s *string) error {
	*s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ReplaceAll(*s, "\r\n", "\n")))
	if *s == "" {
		return httpx.Invalidf("%s不能为空", httpx.Term("内容"))
	}
	if utf8.RuneCountInString(*s) > maxTicketContent {
		return httpx.Invalidf("内容不能超过 %d 个字符", maxTicketContent)
	}
	return nil
}

// Create 由用户新建工单。
func (t *Tickets) Create(ctx context.Context, userID int64, in TicketInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	key := strconv.FormatInt(userID, 10)
	if !t.creations.Take(key) {
		return 0, httpx.ErrRateLimited
	}
	err = t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		id, err = t.Open(ctx, q, userID, in)
		return err
	})
	if err != nil {
		t.creations.Refund(key)
	}
	return id, err
}

// Open 在 q 所属的事务内新建工单，并通知管理员。用户已有未关闭的工单时返回冲突错误，由唯一索引保证。
func (t *Tickets) Open(ctx context.Context, q *db.Queries, userID int64, in TicketInput) (int64, error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	id, err := q.CreateTicket(ctx, db.CreateTicketParams{UserID: userID, Subject: in.Subject, Level: string(in.Level)})
	if store.IsDuplicate(err) {
		return 0, httpx.Conflict("你有未关闭的工单，请在该工单中继续沟通，或关闭后再新建")
	}
	if err != nil {
		return 0, err
	}
	if err := q.CreateTicketMessage(ctx, db.CreateTicketMessageParams{TicketID: id, Content: in.Content}); err != nil {
		return 0, err
	}
	return id, t.bot.notifyTicket(ctx, q, "新工单", db.Ticket{ID: id, UserID: userID, Subject: in.Subject, Level: string(in.Level)}, in.Content)
}

// Submit 在 q 所属的事务内以用户身份提交内容并通知管理员，返回工单 ID：已有未关闭的工单时追加到该工单，否则新建。
// 用户必须已锁定，期间不会有新的工单。
func (t *Tickets) Submit(ctx context.Context, q *db.Queries, userID int64, in TicketInput) (int64, error) {
	id, err := q.LockOpenTicket(ctx, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return t.Open(ctx, q, userID, in)
	}
	if err != nil {
		return 0, err
	}
	if err := t.addMessage(ctx, q, db.CreateTicketMessageParams{TicketID: id, Content: in.Content}); err != nil {
		return 0, err
	}
	ticket, err := q.TicketByID(ctx, id)
	if err != nil {
		return 0, err
	}
	return id, t.bot.notifyTicket(ctx, q, "用户回复了工单", ticket, in.Content)
}

// Reply 由用户回复自己的工单。
func (t *Tickets) Reply(ctx context.Context, userID, id int64, content string) error {
	if err := normalizeTicketContent(&content); err != nil {
		return err
	}
	key := strconv.FormatInt(userID, 10)
	if !t.replies.Take(key) {
		return httpx.ErrRateLimited
	}
	err := t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		ticket, err := q.LockUserTicket(ctx, db.LockUserTicketParams{ID: id, UserID: userID})
		if err != nil {
			return notFound(err)
		}
		if TicketStatus(ticket.Status) == TicketClosed {
			return httpx.Conflict("工单已关闭，不能再回复")
		}
		if t.settings.Get().Site.TicketMustWaitReply && TicketReplyStatus(ticket.ReplyStatus) == TicketWaiting {
			return httpx.Conflict("请等待客服回复后再发送")
		}
		count, err := q.CountTicketMessages(ctx, id)
		if err != nil {
			return err
		}
		if count >= maxTicketMessages {
			return httpx.Conflict("这个工单的消息过多，请关闭后新建工单")
		}
		if err := t.addMessage(ctx, q, db.CreateTicketMessageParams{TicketID: id, Content: content}); err != nil {
			return err
		}
		return t.bot.notifyTicket(ctx, q, "用户回复了工单", ticket, content)
	})
	if err != nil {
		t.replies.Refund(key)
	}
	return err
}

// Answer 在 q 所属的事务内以客服身份回复工单，并邮件通知用户。已关闭的工单也能回复，但不会重新打开。
// 调用方必须先确认操作人是管理员。
func (t *Tickets) Answer(ctx context.Context, q *db.Queries, id int64, content string) error {
	return t.answer(ctx, q, db.CreateTicketMessageParams{TicketID: id, Content: content})
}

func (t *Tickets) answer(ctx context.Context, q *db.Queries, message db.CreateTicketMessageParams) error {
	id, content := message.TicketID, message.Content
	if err := normalizeTicketContent(&content); err != nil {
		return err
	}
	ticket, err := q.TicketByID(ctx, id)
	if err != nil {
		return notFound(err)
	}
	// 通知间隔记录在用户上，按先用户后工单的顺序加锁
	user, err := q.LockUser(ctx, ticket.UserID)
	if err != nil {
		return notFound(err)
	}
	if _, err := q.LockTicket(ctx, id); err != nil {
		return notFound(err)
	}
	message.FromAdmin, message.Content = true, content
	if err := t.addMessage(ctx, q, message); err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	if !t.mailer.Available() || (user.TicketMailedAt != nil && now.Before(user.TicketMailedAt.Add(ticketMailInterval))) {
		return nil
	}
	if err := q.MarkTicketMailed(ctx, db.MarkTicketMailedParams{TicketMailedAt: &now, ID: user.ID}); err != nil {
		return err
	}
	vars := map[string]string{"subject": ticket.Subject, "content": content}
	if site := t.settings.Get().Site.SiteURL; site != "" {
		vars["link"] = fmt.Sprintf("%s/tickets/%d", site, id)
	}
	return t.mailer.Send(ctx, q, Mail{Template: MailTicketReply, To: user.Email, Vars: vars})
}

// AnswerNow 由管理员 operator 在页面上回复，在单独的事务中执行。以相同的 request 重复提交时不再执行。
func (t *Tickets) AnswerNow(ctx context.Context, operator, id int64, request RequestID, content string) error {
	hash, err := request.fingerprint(operator, struct {
		ID      int64
		Content string
	}{id, content})
	if err != nil {
		return err
	}
	key := sql.NullString{String: string(request), Valid: true}
	err = t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		return t.answer(ctx, q, db.CreateTicketMessageParams{
			TicketID: id, Content: content, RequestID: key, RequestHash: sql.NullString{String: hash, Valid: true},
		})
	})
	if !store.IsDuplicate(err) {
		return err
	}
	saved, err := t.store.TicketRequestHash(ctx, key)
	if err != nil {
		return err
	}
	if saved.String != hash {
		return errRequestReused
	}
	return nil
}

// addMessage 追加一条消息并更新回复状态与未查看标记，调用前必须锁定工单。
func (t *Tickets) addMessage(ctx context.Context, q *db.Queries, message db.CreateTicketMessageParams) error {
	if err := q.CreateTicketMessage(ctx, message); err != nil {
		return err
	}
	status := TicketWaiting
	if message.FromAdmin {
		status = TicketReplied
	}
	return q.SetTicketReplied(ctx, db.SetTicketRepliedParams{ReplyStatus: string(status), Unread: message.FromAdmin, ID: message.TicketID})
}

// CloseOwn 由用户关闭自己的工单。
func (t *Tickets) CloseOwn(ctx context.Context, userID, id int64) error {
	return affected(t.store.CloseUserTicket(ctx, db.CloseUserTicketParams{ID: id, UserID: userID}))
}

// Close 由管理员关闭工单。
func (t *Tickets) Close(ctx context.Context, id int64) error {
	return affected(t.store.CloseTicket(ctx, id))
}

// CloseIdle 关闭客服回复后用户超过 ticketIdle 没有回复的工单，由定时任务调用，可以重复或同时执行。
func (t *Tickets) CloseIdle(ctx context.Context, now time.Time) error {
	return t.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		return q.CloseIdleTickets(ctx, now.UTC().Add(-ticketIdle))
	})
}

// Own 分页返回用户自己的工单，最新的在前。
func (t *Tickets) Own(ctx context.Context, userID int64, page httpx.Page) ([]db.Ticket, int64, error) {
	total, err := t.store.CountUserTickets(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	rows, err := t.store.UserTickets(ctx, db.UserTicketsParams{UserID: userID, Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// OwnByID 返回用户自己的一个工单及 ID 大于 after 的消息，并标记为已查看。他人的工单视为不存在。
func (t *Tickets) OwnByID(ctx context.Context, userID, id, after int64) (db.Ticket, []db.TicketMessagesRow, error) {
	ticket, err := t.store.UserTicket(ctx, db.UserTicketParams{ID: id, UserID: userID})
	if err != nil {
		return ticket, nil, notFound(err)
	}
	if ticket.Unread {
		// 先清除标记再读取消息，此后到达的回复会重新标记，不会漏掉提醒
		if err := t.store.ReadUserTicket(ctx, db.ReadUserTicketParams{ID: id, UserID: userID}); err != nil {
			return ticket, nil, err
		}
	}
	messages, err := t.store.TicketMessages(ctx, db.TicketMessagesParams{TicketID: id, ID: after})
	return ticket, messages, err
}

// CountUnread 返回用户有未查看回复的工单数。
func (t *Tickets) CountUnread(ctx context.Context, userID int64) (int64, error) {
	return t.store.CountUnreadTickets(ctx, userID)
}

// ByID 返回工单及 ID 大于 after 的消息，供管理端使用。
func (t *Tickets) ByID(ctx context.Context, id, after int64) (db.Ticket, []db.TicketMessagesRow, error) {
	ticket, err := t.store.TicketByID(ctx, id)
	if err != nil {
		return ticket, nil, notFound(err)
	}
	messages, err := t.store.TicketMessages(ctx, db.TicketMessagesParams{TicketID: id, ID: after})
	return ticket, messages, err
}

// TicketFilter 中的空串表示不限。
type TicketFilter struct {
	// Query 匹配邮箱或主题的一部分
	Query       string
	Status      TicketStatus
	ReplyStatus TicketReplyStatus
	Level       TicketLevel
	UserID      *int64
}

// List 分页返回全部用户的工单。sort 为空时最近有消息的在前，为 waiting 时按等待客服回复的时间升序，前面加 - 表示降序。
func (t *Tickets) List(ctx context.Context, f TicketFilter, sort string, page httpx.Page) ([]db.ListTicketsRow, int64, error) {
	if f.Status != "" && !f.Status.valid() {
		return nil, 0, httpx.Invalid("工单状态不正确")
	}
	if f.ReplyStatus != "" && !f.ReplyStatus.valid() {
		return nil, 0, httpx.Invalid("回复状态不正确")
	}
	if f.Level != "" && !f.Level.valid() {
		return nil, 0, httpx.Invalid("工单级别不正确")
	}
	if sort != "" && sort != "waiting" && sort != "-waiting" {
		return nil, 0, httpx.Invalid("不支持的排序字段")
	}
	var pattern string
	if query := strings.TrimSpace(f.Query); query != "" {
		pattern = "%" + likeEscaper.Replace(query) + "%"
	}
	total, err := t.store.CountTickets(ctx, db.CountTicketsParams{
		Pattern: pattern, Status: string(f.Status), ReplyStatus: string(f.ReplyStatus), Level: string(f.Level), UserID: f.UserID,
	})
	if err != nil {
		return nil, 0, err
	}
	params := db.ListTicketsParams{
		Pattern: pattern, Status: string(f.Status), ReplyStatus: string(f.ReplyStatus), Level: string(f.Level), UserID: f.UserID,
		Limit: page.Limit, Offset: page.Offset,
	}
	if sort == "" {
		rows, err := t.store.ListTickets(ctx, params)
		return rows, total, err
	}
	waiting, err := t.store.ListTicketsByWaiting(ctx, db.ListTicketsByWaitingParams{
		Pattern: params.Pattern, Status: params.Status, ReplyStatus: params.ReplyStatus, Level: params.Level, UserID: params.UserID,
		LongestFirst: sort == "-waiting", Limit: params.Limit, Offset: params.Offset,
	})
	rows := make([]db.ListTicketsRow, len(waiting))
	for i, row := range waiting {
		rows[i] = db.ListTicketsRow(row)
	}
	return rows, total, err
}

// CountWaiting 返回等待客服回复的工单数。
func (t *Tickets) CountWaiting(ctx context.Context) (int64, error) {
	return t.store.CountWaitingTickets(ctx)
}
