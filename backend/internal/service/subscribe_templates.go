package service

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

// SubscribeTemplates 保存各种格式的订阅模板。解析好的模板放在内存中，生成订阅时不查数据库。
type SubscribeTemplates struct {
	store    *store.Store
	settings *SettingsStore
	builtin  map[subscribe.Format]*subscribe.Template
	current  atomic.Pointer[map[subscribe.Format]*subscribe.Template]
	// 修改逐个进行，使内存与数据库的先后一致
	mu sync.Mutex
}

// NewSubscribeTemplates 读取全部模板。自定义的内容无法解析时使用内置模板，不影响其他用户更新订阅。
func NewSubscribeTemplates(ctx context.Context, s *store.Store, settings *SettingsStore) (*SubscribeTemplates, error) {
	rows, err := s.ListSubscribeTemplates(ctx)
	if err != nil {
		return nil, err
	}
	builtin := map[subscribe.Format]*subscribe.Template{}
	for _, format := range subscribe.TemplateFormats {
		if builtin[format], err = format.NewTemplate(format.DefaultTemplate()); err != nil {
			return nil, err
		}
	}
	templates := maps.Clone(builtin)
	for _, row := range rows {
		format := subscribe.Format(row.Name)
		if !slices.Contains(subscribe.TemplateFormats, format) {
			continue
		}
		if custom, err := format.NewTemplate(row.Content); err != nil {
			slog.Error("订阅模板不正确，已改用内置模板", "format", format, "err", err)
		} else {
			templates[format] = custom
		}
	}
	out := &SubscribeTemplates{store: s, settings: settings, builtin: builtin}
	out.current.Store(&templates)
	return out, nil
}

// get 返回解析好的模板，不使用模板的格式返回 nil。站点名称或网址修改后，自定义模板可能不再正确，此时返回内置模板。
func (t *SubscribeTemplates) get(format subscribe.Format, settings *Settings) *subscribe.Template {
	template := (*t.current.Load())[format]
	if template == nil || template.Usable(settings.Site.Name, settings.SubscribeURL(sampleToken)) {
		return template
	}
	return t.builtin[format]
}

// set 替换一个模板，先由 save 写入数据库。
func (t *SubscribeTemplates) set(format subscribe.Format, template *subscribe.Template, save func() error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := save(); err != nil {
		return err
	}
	next := maps.Clone(*t.current.Load())
	next[format] = template
	t.current.Store(&next)
	return nil
}

// SubscribeTemplateInfo 是模板当前使用的内容。
type SubscribeTemplateInfo struct {
	Name      subscribe.Format
	Content   string
	Variables []string
	// UpdatedAt 是自定义内容的保存时间，使用内置内容时为 nil
	UpdatedAt *time.Time
}

func (t *SubscribeTemplates) List(ctx context.Context) ([]SubscribeTemplateInfo, error) {
	rows, err := t.store.ListSubscribeTemplates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]SubscribeTemplateInfo, len(subscribe.TemplateFormats))
	for i, format := range subscribe.TemplateFormats {
		out[i] = SubscribeTemplateInfo{Name: format, Content: format.DefaultTemplate(), Variables: format.Variables()}
		for _, row := range rows {
			if row.Name == string(format) {
				out[i].Content, out[i].UpdatedAt = row.Content, &row.UpdatedAt
			}
		}
	}
	return out, nil
}

func (t *SubscribeTemplates) Get(ctx context.Context, format subscribe.Format) (SubscribeTemplateInfo, error) {
	list, err := t.List(ctx)
	if err != nil {
		return SubscribeTemplateInfo{}, err
	}
	i := slices.IndexFunc(list, func(v SubscribeTemplateInfo) bool { return v.Name == format })
	if i < 0 {
		return SubscribeTemplateInfo{}, httpx.ErrNotFound
	}
	return list[i], nil
}

// parse 解析模板，并检查能否用于当前的站点名称和网址。
func (t *SubscribeTemplates) parse(format subscribe.Format, content string) (*subscribe.Template, error) {
	if !slices.Contains(subscribe.TemplateFormats, format) {
		return nil, httpx.ErrNotFound
	}
	template, err := format.NewTemplate(content)
	if err != nil {
		return nil, err
	}
	settings := t.settings.Get()
	return template, template.Check(settings.Site.Name, settings.SubscribeURL(sampleToken))
}

// Save 检查并保存模板，对之后的订阅请求立即生效。
func (t *SubscribeTemplates) Save(ctx context.Context, format subscribe.Format, content string) error {
	template, err := t.parse(format, content)
	if err != nil {
		return err
	}
	return t.set(format, template, func() error {
		return t.store.SaveSubscribeTemplate(ctx, db.SaveSubscribeTemplateParams{Name: string(format), Content: content})
	})
}

// Reset 恢复内置内容。
func (t *SubscribeTemplates) Reset(ctx context.Context, format subscribe.Format) error {
	if !slices.Contains(subscribe.TemplateFormats, format) {
		return httpx.ErrNotFound
	}
	return t.set(format, t.builtin[format], func() error { return t.store.DeleteSubscribeTemplate(ctx, string(format)) })
}

// sampleToken 是示例用户的订阅令牌，不对应任何用户。
const sampleToken = "00000000000000000000000000000000"

// Preview 用示例用户渲染尚未保存的模板。节点使用站点现有的节点，便于检查按名称分组的结果，没有时使用示例节点。
func (t *SubscribeTemplates) Preview(ctx context.Context, format subscribe.Format, content string) (string, error) {
	template, err := t.parse(format, content)
	if err != nil {
		return "", err
	}
	servers, err := t.store.ListServers(ctx)
	if err != nil {
		return "", err
	}
	if err := serverList(servers).inherit(ctx, t.store.Queries); err != nil {
		return "", err
	}
	servers = slices.DeleteFunc(servers, func(s db.Server) bool { return !s.Visible || !s.Enabled })
	if len(servers) == 0 {
		servers = subscribe.SampleServers()
	}
	settings := t.settings.Get()
	r := &subscribe.Request{
		User: subscribe.SampleUser(), Servers: servers, Client: subscribe.Client{Format: format}, Template: template,
		SiteName: settings.Site.Name, URL: settings.SubscribeURL(sampleToken), ShowProtocol: settings.Subscribe.ShowProtocolInName,
		ShowTags: settings.Subscribe.ShowTagsInName,
	}
	if settings.Subscribe.ShowInfoNodes {
		r.Notes = subscribe.SampleNotes()
	}
	body, _, err := r.Render()
	return string(body), err
}
