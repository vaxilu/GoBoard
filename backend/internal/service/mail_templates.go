package service

import (
	"cmp"
	"context"
	"database/sql"
	"embed"
	"errors"
	"html"
	"regexp"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// MailTemplate 是邮件模板的名称。
type MailTemplate string

const (
	MailVerify        MailTemplate = "verify"
	MailNotify        MailTemplate = "notify"
	MailRemindExpire  MailTemplate = "remind_expire"
	MailRemindTraffic MailTemplate = "remind_traffic"
	MailLogin         MailTemplate = "mail_login"
	MailTicketReply   MailTemplate = "ticket_reply"
)

var mailTemplates = []MailTemplate{MailVerify, MailNotify, MailRemindExpire, MailRemindTraffic, MailLogin, MailTicketReply}

func (t MailTemplate) valid() bool { return slices.Contains(mailTemplates, t) }

// MailVariable 是模板中可以使用的变量，写作 {{name}} 或 {{name|默认值}}。
type MailVariable struct {
	Name string
	// Required 的变量必须出现在正文中
	Required bool
	// Example 用于预览和测试邮件
	Example string
	// secret 的内容不写入发送日志
	secret bool
}

// variables 返回模板的专用变量，另外所有模板都能使用 name（站点名称）和 url（用户端网址）。
func (t MailTemplate) variables() []MailVariable {
	switch t {
	case MailVerify:
		return []MailVariable{{Name: "code", Required: true, Example: "12345678", secret: true}, {Name: "minutes", Example: "10"}}
	case MailNotify:
		return []MailVariable{{Name: "content", Required: true, Example: "这是一封测试邮件。\n收到它说明发件设置正确。"}, {Name: "subject", Example: "测试邮件"}}
	case MailRemindExpire:
		return []MailVariable{{Name: "plan", Example: "基础套餐"}, {Name: "expired_at", Example: "2030-01-01 12:00"}}
	case MailRemindTraffic:
		return []MailVariable{
			{Name: "plan", Example: "基础套餐"}, {Name: "percent", Example: "85"},
			{Name: "used", Example: "85.00 GB"}, {Name: "limit", Example: "100.00 GB"},
		}
	case MailLogin:
		return []MailVariable{
			{Name: "link", Required: true, Example: "https://example.com/login", secret: true}, {Name: "minutes", Example: "10"},
		}
	case MailTicketReply:
		return []MailVariable{
			{Name: "content", Required: true, Example: "你好，问题已经处理。\n请重新导入订阅后再试。"},
			{Name: "subject", Example: "无法连接节点"}, {Name: "link", Example: "https://example.com/tickets/1"},
		}
	default:
		panic("未知邮件模板：" + string(t))
	}
}

func (t MailTemplate) defaultSubject() string {
	switch t {
	case MailVerify:
		return "{{name}} 验证码"
	case MailNotify:
		return "{{subject}}"
	case MailRemindExpire:
		return "{{name}} 套餐即将到期"
	case MailRemindTraffic:
		return "{{name}} 流量即将用完"
	case MailLogin:
		return "登录 {{name}}"
	case MailTicketReply:
		return "工单有新回复：{{subject}}"
	default:
		panic("未知邮件模板：" + string(t))
	}
}

//go:embed mail_templates/*.html
var mailTemplateFiles embed.FS

var mailButton = regexp.MustCompile(`\[\[button:([^|\]]+)\|([^\]]+)\]\]`)

func (t MailTemplate) defaultContent() string {
	read := func(name string) string {
		b, err := mailTemplateFiles.ReadFile("mail_templates/" + name + ".html")
		if err != nil {
			panic(err)
		}
		return strings.TrimSpace(string(b))
	}
	body := mailButton.ReplaceAllString(read(string(t)), read("button"))
	return strings.Replace(read("layout"), "[[body]]", body, 1)
}

// MailContent 是邮件的主题与 HTML 正文，保存为模板时含有变量。
type MailContent struct {
	Subject string `json:"subject"`
	Content string `json:"content"`
}

const maxMailContent = 256 << 10

// mailSection 是变量有值时才出现的一段内容，写作 {{#name}}…{{/name}}，不支持嵌套。
var mailSection = regexp.MustCompile(`(?s)\{\{#([A-Za-z0-9_.-]+)\}\}(.*?)\{\{/([A-Za-z0-9_.-]+)\}\}`)

var mailSectionTag = regexp.MustCompile(`\{\{[#/]([A-Za-z0-9_.-]+)\}\}`)

var mailPlaceholder = regexp.MustCompile(`\{\{\s*([A-Za-z0-9_.-]+)\s*(?:\|([^{}]*))?\}\}`)

// expandMail 替换变量。没有值的变量使用默认值，没有默认值时为空；escape 处理每个替换进去的值。
func expandMail(s string, vars map[string]string, escape func(string) string) string {
	s = mailSection.ReplaceAllStringFunc(s, func(match string) string {
		m := mailSection.FindStringSubmatch(match)
		if vars[m[1]] == "" {
			return ""
		}
		return m[2]
	})
	return mailPlaceholder.ReplaceAllStringFunc(s, func(match string) string {
		m := mailPlaceholder.FindStringSubmatch(match)
		return escape(cmp.Or(vars[m[1]], strings.TrimSpace(m[2])))
	})
}

func escapeMailHTML(s string) string {
	return strings.ReplaceAll(html.EscapeString(strings.ReplaceAll(s, "\r\n", "\n")), "\n", "<br>")
}

// mailSubject 去掉换行和控制字符，变量的内容不能在邮件头中另起一行。
func mailSubject(s string) string {
	return oneLine(s, 255)
}

func (c MailContent) render(vars map[string]string) MailContent {
	return MailContent{
		Subject: mailSubject(expandMail(c.Subject, vars, func(s string) string { return s })),
		Content: expandMail(c.Content, vars, escapeMailHTML),
	}
}

// normalize 整理并校验管理员提交的模板。
func (c *MailContent) normalize(t MailTemplate) error {
	if err := normalizeText("邮件主题", &c.Subject, 255); err != nil {
		return err
	}
	if c.Subject == "" {
		return httpx.Invalid("请填写邮件主题")
	}
	if len(c.Content) > maxMailContent {
		return httpx.Invalid("邮件内容不能超过 256 KB")
	}
	known := []string{"name", "url"}
	for _, v := range t.variables() {
		known = append(known, v.Name)
	}
	used := map[string]bool{}
	for _, text := range []string{c.Subject, c.Content} {
		names := mailPlaceholder.FindAllStringSubmatch(text, -1)
		for _, m := range mailSection.FindAllStringSubmatch(text, -1) {
			if m[1] != m[3] {
				return httpx.Invalidf("条件段落 {{#%s}} 没有正确结束", m[1])
			}
			names = append(names, m)
		}
		if m := mailSectionTag.FindStringSubmatch(mailSection.ReplaceAllString(text, "$2")); m != nil {
			return httpx.Invalidf("条件段落 {{#%s}} 没有正确结束", m[1])
		}
		for _, m := range names {
			if !slices.Contains(known, m[1]) {
				return httpx.Invalidf("该模板没有变量 {{%s}}", m[1])
			}
		}
	}
	// 条件段落可能不出现，必填的变量要写在它外面
	for _, m := range mailPlaceholder.FindAllStringSubmatch(mailSection.ReplaceAllString(c.Content, ""), -1) {
		used[m[1]] = true
	}
	for _, v := range t.variables() {
		if v.Required && !used[v.Name] {
			return httpx.Invalidf("邮件内容缺少变量 {{%s}}", v.Name)
		}
	}
	return nil
}

// MailTemplateInfo 是模板当前使用的内容。
type MailTemplateInfo struct {
	Name MailTemplate
	MailContent
	Variables []MailVariable
	// UpdatedAt 是自定义内容的保存时间，使用内置内容时为 nil
	UpdatedAt *time.Time
}

func (t MailTemplate) info(custom *db.MailTemplate) MailTemplateInfo {
	out := MailTemplateInfo{Name: t, Variables: t.variables()}
	if custom == nil {
		out.MailContent = MailContent{t.defaultSubject(), t.defaultContent()}
	} else {
		out.MailContent, out.UpdatedAt = MailContent{custom.Subject, custom.Content}, &custom.UpdatedAt
	}
	return out
}

// Templates 返回全部模板。
func (m *Mailer) Templates(ctx context.Context) ([]MailTemplateInfo, error) {
	rows, err := m.store.ListMailTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]MailTemplateInfo, len(mailTemplates))
	for i, t := range mailTemplates {
		var custom *db.MailTemplate
		if j := slices.IndexFunc(rows, func(r db.MailTemplate) bool { return r.Name == string(t) }); j >= 0 {
			custom = &rows[j]
		}
		out[i] = t.info(custom)
	}
	return out, nil
}

func (m *Mailer) Template(ctx context.Context, t MailTemplate) (MailTemplateInfo, error) {
	if !t.valid() {
		return MailTemplateInfo{}, httpx.ErrNotFound
	}
	row, err := m.store.MailTemplate(ctx, string(t))
	if errors.Is(err, sql.ErrNoRows) {
		return t.info(nil), nil
	}
	return t.info(&row), err
}

func (m *Mailer) SaveTemplate(ctx context.Context, t MailTemplate, c MailContent) error {
	if !t.valid() {
		return httpx.ErrNotFound
	}
	if err := c.normalize(t); err != nil {
		return err
	}
	return m.store.SaveMailTemplate(ctx, db.SaveMailTemplateParams{Name: string(t), Subject: c.Subject, Content: c.Content})
}

// ResetTemplate 恢复内置内容。
func (m *Mailer) ResetTemplate(ctx context.Context, t MailTemplate) error {
	if !t.valid() {
		return httpx.ErrNotFound
	}
	return m.store.DeleteMailTemplate(ctx, string(t))
}

// Preview 用示例内容渲染尚未保存的模板。
func (m *Mailer) Preview(t MailTemplate, c MailContent) (MailContent, error) {
	if !t.valid() {
		return MailContent{}, httpx.ErrNotFound
	}
	if err := c.normalize(t); err != nil {
		return MailContent{}, err
	}
	return c.render(m.exampleVars(t)), nil
}

func (m *Mailer) exampleVars(t MailTemplate) map[string]string {
	vars := map[string]string{"name": m.settings.Get().Site.Name, "url": cmp.Or(m.settings.Get().Site.SiteURL, "https://example.com")}
	for _, v := range t.variables() {
		vars[v.Name] = v.Example
	}
	return vars
}
