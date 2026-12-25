package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/wneessen/go-mail"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Mailer 管理邮件模板并发送邮件。
type Mailer struct {
	store    *store.Store
	users    *Users
	settings *SettingsStore
	jobs     *Jobs
	// tlsConfig 为 nil 时使用系统信任的证书
	tlsConfig *tls.Config
}

const (
	mailJob      = "mail.send"
	broadcastJob = "mail.broadcast"
	// mailTimeout 是连接服务器和每次读写的时限
	mailTimeout = 15 * time.Second
)

var ErrMailUnavailable = httpx.New(http.StatusServiceUnavailable, "mail_unavailable", "邮件服务未配置，请联系管理员")

func NewMailer(s *store.Store, users *Users, settings *SettingsStore, jobs *Jobs) *Mailer {
	m := &Mailer{store: s, users: users, settings: settings, jobs: jobs}
	jobs.Handle(mailJob, m.deliver)
	jobs.Handle(broadcastJob, m.broadcastBatch)
	return m
}

// Mail 是一封待发送的邮件。Vars 是模板变量，内容为纯文本，插入时转义并保留换行。
type Mail struct {
	Template MailTemplate      `json:"template"`
	To       string            `json:"to"`
	Vars     map[string]string `json:"vars"`
	// BroadcastID 是所属的群发，停止群发后不再发送
	BroadcastID int64 `json:"broadcast_id,omitempty"`
}

// Available 表示是否已配置发件服务器。
func (m *Mailer) Available() bool { return m.settings.Get().Email.Host != "" }

// Send 把邮件加入任务队列，失败时自动重试。q 属于事务时随事务提交或回滚，事务外传 store.Queries。
// 没有配置发件服务器时不发送，也不报错；必须发出的场景先用 Available 检查。
func (m *Mailer) Send(ctx context.Context, q *db.Queries, mail Mail) error {
	if !m.Available() {
		return nil
	}
	return m.jobs.Enqueue(ctx, q, mailJob, mail, JobOptions{})
}

// sendBulk 在指定时间发送一封大批量邮件中的一封，不影响其他邮件。
func (m *Mailer) sendBulk(ctx context.Context, q *db.Queries, mail Mail, at time.Time) error {
	return m.jobs.Enqueue(ctx, q, mailJob, mail, JobOptions{RunAt: at, Priority: JobBulk})
}

const (
	// bulkInterval 是大批量邮件之间的间隔
	bulkInterval = 500 * time.Millisecond
	// bulkFailures 是判断发件服务器故障所需的失败次数
	bulkFailures = 20
	bulkWindow   = 10 * time.Minute
)

// congested 判断是否应推迟大批量邮件：没有配置发件服务器、邮件积压，或最近 bulkWindow 内多数发送失败。
// 失败记录过了 bulkWindow 后不再计入，因此会自动恢复并试发下一批。
func (m *Mailer) congested(ctx context.Context, q *db.Queries, now time.Time) (bool, error) {
	if !m.Available() {
		return true, nil
	}
	overdue, err := q.CountOverdueJobs(ctx, db.CountOverdueJobsParams{Priority: int8(JobBulk), RunAt: jobTime(now)})
	if err != nil || overdue > broadcastBatch/2 {
		return true, err
	}
	stats, err := q.BulkMailStats(ctx, now.UTC().Add(-bulkWindow))
	return stats.Failed >= bulkFailures && stats.Failed*2 >= stats.Total, err
}

// deliver 立即发送一封邮件。重试没有意义的错误用 Permanent 包装。
func (m *Mailer) deliver(ctx context.Context, msg Mail) error {
	if msg.BroadcastID != 0 {
		if active, err := m.store.BroadcastActive(ctx, msg.BroadcastID); err != nil || !active {
			return err
		}
	}
	return m.attempt(ctx, msg, func(content MailContent) error { return m.smtpSend(ctx, msg.To, content) })
}

// drop 放弃发送一封邮件，在发送日志中写明原因。
func (m *Mailer) drop(ctx context.Context, msg Mail, reason string) error {
	err := m.attempt(ctx, msg, func(MailContent) error { return errDropped{reason} })
	if errors.As(err, &errDropped{}) {
		return nil
	}
	return err
}

type errDropped struct{ reason string }

func (e errDropped) Error() string { return e.reason }

// attempt 渲染邮件并交给 send 发送，把结果写入发送日志。
func (m *Mailer) attempt(ctx context.Context, msg Mail, send func(MailContent) error) error {
	info, err := m.Template(ctx, msg.Template)
	if err != nil {
		return err
	}
	site := m.settings.Get().Site
	vars := map[string]string{"name": site.Name, "url": site.SiteURL}
	logged := map[string]string{"name": site.Name, "url": site.SiteURL}
	for name, value := range msg.Vars {
		vars[name], logged[name] = value, value
	}
	for _, v := range info.Variables {
		if v.secret {
			logged[v.Name] = SecretMask
		}
	}
	err = send(info.MailContent.render(vars))
	entry := db.CreateMailLogParams{
		Email: msg.To, Template: string(msg.Template), Subject: info.MailContent.render(logged).Subject,
	}
	if err != nil {
		entry.Error = jobError(err)
	}
	// 邮件已经发出，不能因为写日志失败而重发
	logCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if logErr := m.store.CreateMailLog(logCtx, entry); logErr != nil {
		slog.Error("记录邮件发送日志失败", "template", msg.Template, "err", logErr)
	}
	return err
}

func (m *Mailer) smtpSend(ctx context.Context, to string, content MailContent) error {
	settings := m.settings.Get()
	client, err := m.client(settings.Email)
	if err != nil {
		return err
	}
	message := mail.NewMsg(mail.WithNoDefaultUserAgent())
	if err := message.FromFormat(settings.Site.Name, settings.Email.FromAddress); err != nil {
		return err
	}
	if err := message.To(to); err != nil {
		return Permanent(&mailFailure{reason: httpx.Term("收件地址格式不正确")})
	}
	message.Subject(content.Subject)
	message.SetDate()
	message.SetMessageIDWithValue(rand.Text() + "@" + domainOf(settings.Email.FromAddress))
	message.SetBodyString(mail.TypeTextHTML, content.Content)

	err = client.DialAndSendWithContext(ctx, message)
	// 服务器收下邮件后，断开连接时的错误不影响结果，重试会重复发送
	if message.IsDelivered() {
		return nil
	}
	failure := newMailFailure(err)
	slog.WarnContext(ctx, "邮件发送失败", "host", settings.Email.Host, "port", settings.Email.Port, "reason", failure, "err", settings.Email.failureDetail(err))
	if recipientRejected(err) {
		return Permanent(failure)
	}
	return failure
}

// mailFailure 是归类后的失败原因，可以显示给管理员并写入发送日志，详细原因只写入程序日志。
// 不包含对方发来的内容，拒绝连接、超时和对方不是邮件服务器归为同一种原因，减少借发件服务器设置探测内网得到的信息。
// 仍能看出端口开放的情况：证书无效、要求加密、登录失败等只在连接成功后才会出现，响应时间也有差别。
type mailFailure struct {
	reason httpx.Term
	// code 是服务器返回的状态码，没有时为 0
	code int
}

func (f *mailFailure) Error() string {
	if f.code == 0 {
		return string(f.reason)
	}
	return fmt.Sprintf("%s (%d)", f.reason, f.code)
}

// visible 返回接口的错误。
func (f *mailFailure) visible() error {
	if f.code == 0 {
		return httpx.Invalidf("发送失败：%s", f.reason)
	}
	return httpx.Invalidf("发送失败：%s (%d)", f.reason, f.code)
}

// TranslateMailError 翻译发送日志中的失败原因，末尾的状态码不变。
func TranslateMailError(reason string, translate httpx.Translate) string {
	text, code, found := strings.Cut(reason, " (")
	if !found {
		return translate(httpx.Term(reason))
	}
	return translate(httpx.Term(text)) + " (" + code
}

func newMailFailure(err error) *mailFailure {
	if failed, ok := errors.AsType[*mail.SendError](err); ok {
		switch code := failed.ErrorCode(); {
		case code == 0:
			return &mailFailure{reason: httpx.Term("与发件服务器的连接中断")}
		case failed.Reason == mail.ErrSMTPRcptTo:
			return &mailFailure{httpx.Term("收件地址被拒收"), code}
		case failed.Reason == mail.ErrSMTPMailFrom:
			return &mailFailure{httpx.Term("发件地址被拒绝"), code}
		default:
			return &mailFailure{httpx.Term("邮件内容被拒收"), code}
		}
	}
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		switch reply.Code {
		// RFC 4954 中与登录有关的状态码
		case 432, 454, 530, 534, 535, 538:
			return &mailFailure{httpx.Term("认证失败，请检查用户名和密码"), reply.Code}
		default:
			return &mailFailure{httpx.Term("发件服务器拒绝了连接"), reply.Code}
		}
	}
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return &mailFailure{reason: httpx.Term("发件服务器的 TLS 证书无效")}
	}
	_, network := errors.AsType[net.Error](err)
	_, plain := errors.AsType[tls.RecordHeaderError](err)
	_, protocol := errors.AsType[textproto.ProtocolError](err)
	if network || plain || protocol || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return &mailFailure{reason: httpx.Term("无法与发件服务器建立连接，请检查地址、端口和加密方式")}
	}
	// 其余是 go-mail 在协商阶段给出的错误，如服务器没有提供所需的扩展
	return &mailFailure{reason: httpx.Term("加密或认证协商失败，请检查加密方式、用户名和密码")}
}

// failureDetail 返回写入程序日志的详细原因。服务器可能原样返回登录时提交的内容，需要遮盖密码及其编码。
func (s *EmailSettings) failureDetail(err error) string {
	text := err.Error()
	if password := string(s.Password); password != "" {
		encode := base64.StdEncoding.EncodeToString
		text = strings.NewReplacer(
			encode([]byte("\x00"+s.Username+"\x00"+password)), "***", encode([]byte(password)), "***", password, "***",
		).Replace(text)
	}
	return truncateRunes(MaskEmails(text), jobMaxErrorRunes)
}

var (
	enhancedStatus  = regexp.MustCompile(`\b5\.\d{1,3}\.\d{1,3}\b`)
	unknownMailbox  = regexp.MustCompile(`(?i)no such (user|mailbox|recipient|address)|unknown (user|mailbox|recipient|address)|(user|mailbox|recipient|address) (is )?(unknown|not found)|does(n't| not) exist`)
	badMailboxCodes = []string{"5.1.1", "5.1.2", "5.1.3", "5.1.6", "5.1.10"}
)

// recipientRejected 判断收件邮箱是否不存在。其他 5xx（登录失败、发信超额、内容或来源被拦截）
// 与收件人无关，修正后可以发出，因此仍然重试。
func recipientRejected(err error) bool {
	var failed *mail.SendError
	if !errors.As(err, &failed) || failed.Reason != mail.ErrSMTPRcptTo || failed.ErrorCode() < 500 {
		return false
	}
	if code := enhancedStatus.FindString(err.Error()); code != "" {
		return slices.Contains(badMailboxCodes, code)
	}
	return unknownMailbox.MatchString(err.Error())
}

func (m *Mailer) client(s EmailSettings) (*mail.Client, error) {
	if s.Host == "" {
		return nil, ErrMailUnavailable
	}
	options := []mail.Option{
		mail.WithPort(int(s.Port)), mail.WithTimeout(mailTimeout), mail.WithHELO(domainOf(s.FromAddress)),
	}
	if m.tlsConfig != nil {
		config := m.tlsConfig.Clone()
		config.ServerName = s.Host
		options = append(options, mail.WithTLSConfig(config))
	}
	auth := []mail.SMTPAuthType{
		mail.SMTPAuthSCRAMSHA256, mail.SMTPAuthSCRAMSHA1, mail.SMTPAuthPlain, mail.SMTPAuthLogin, mail.SMTPAuthCramMD5,
	}
	switch s.Encryption {
	case EmailPlain:
		options = append(options, mail.WithTLSPolicy(mail.NoTLS))
		// 没有加密时，优先使用不传输密码原文的方式
		auth = []mail.SMTPAuthType{
			mail.SMTPAuthSCRAMSHA256, mail.SMTPAuthSCRAMSHA1, mail.SMTPAuthCramMD5, mail.SMTPAuthPlainNoEnc, mail.SMTPAuthLoginNoEnc,
		}
	case EmailTLS:
		options = append(options, mail.WithSSL())
	case EmailStartTLS:
		options = append(options, mail.WithTLSPolicy(mail.TLSMandatory))
	default:
		return nil, errors.New("未知邮件加密方式：" + string(s.Encryption))
	}
	if s.Username != "" {
		options = append(options, mail.WithOpportunisticSMTPAuth(auth...), mail.WithUsername(s.Username), mail.WithPassword(string(s.Password)))
	}
	return mail.NewClient(s.Host, options...)
}

func domainOf(email string) string { return email[strings.LastIndexByte(email, '@')+1:] }

// SendTest 用示例内容立即发送一封已保存的模板，失败时返回归类后的原因。
func (m *Mailer) SendTest(ctx context.Context, t MailTemplate, to string) error {
	if !t.valid() {
		return httpx.ErrNotFound
	}
	to, err := normalizeEmail(to)
	if err != nil {
		return err
	}
	if !m.Available() {
		return httpx.Invalid("请先填写发件服务器")
	}
	// 接口的写超时为 60 秒，需要在此之前返回原因
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	err = m.deliver(ctx, Mail{Template: t, To: to, Vars: m.exampleVars(t)})
	if failure, ok := errors.AsType[*mailFailure](err); ok {
		return failure.visible()
	}
	return err
}

type MailLogFilter struct {
	Email    string
	Template MailTemplate
	// Status 为 sent 或 failed，空串表示不限
	Status string
}

func (m *Mailer) Logs(ctx context.Context, f MailLogFilter, page httpx.Page) ([]db.MailLog, int64, error) {
	if f.Template != "" && !f.Template.valid() {
		return nil, 0, httpx.Invalid("邮件模板不正确")
	}
	statuses := f.Status
	switch f.Status {
	case "sent", "failed":
	case "":
		statuses = "sent,failed"
	default:
		return nil, 0, httpx.Invalid("发送状态不正确")
	}
	pattern, ok := emailPattern(f.Email)
	if !ok {
		return nil, 0, nil
	}
	total, err := m.store.CountMailLogs(ctx, db.CountMailLogsParams{Pattern: pattern, Template: string(f.Template), Statuses: statuses})
	if err != nil {
		return nil, 0, err
	}
	rows, err := m.store.ListMailLogs(ctx, db.ListMailLogsParams{
		Pattern: pattern, Template: string(f.Template), Statuses: statuses, Limit: page.Limit, Offset: page.Offset,
	})
	return rows, total, err
}

// Purge 删除 90 天前的发送日志和群发记录。
func (m *Mailer) Purge(ctx context.Context) error {
	before := time.Now().UTC().AddDate(0, 0, -90)
	if err := deleteInBatches(func() (int64, error) { return m.store.PurgeMailLogs(ctx, before) }); err != nil {
		return err
	}
	return deleteInBatches(func() (int64, error) { return m.store.PurgeBroadcasts(ctx, before) })
}
