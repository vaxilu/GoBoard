package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/node"
	"goboard/internal/ratelimit"
	"goboard/internal/store"
	"goboard/internal/store/db"
	"goboard/internal/subscribe"
)

// Subscriptions 决定用户能看到和使用哪些节点，并生成订阅。
type Subscriptions struct {
	store     *store.Store
	settings  *SettingsStore
	templates *SubscribeTemplates
	// 客户端每天只更新几次订阅，限制用于防止反复拉取。同一出口 IP 后可能有很多用户，所以放得较宽
	visitors *ratelimit.Visitors
	users    *ratelimit.Limiter
}

func NewSubscriptions(s *store.Store, settings *SettingsStore, templates *SubscribeTemplates) *Subscriptions {
	return &Subscriptions{
		store: s, settings: settings, templates: templates,
		visitors: ratelimit.NewVisitors(300, 3000, time.Minute), users: ratelimit.New(60, time.Minute),
	}
}

// Servers 返回用户套餐包含的节点，不考虑套餐是否仍有效。
func (s *Subscriptions) Servers(ctx context.Context, user *db.User) ([]db.Server, error) {
	if user.PlanID == nil {
		return nil, nil
	}
	servers, err := s.store.ServersForPlan(ctx, *user.PlanID)
	if err != nil {
		return nil, err
	}
	return servers, serverList(servers).inherit(ctx, s.store.Queries)
}

var tokenPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// ByToken 按订阅令牌取未被封禁的用户，ip 用于限流。
func (s *Subscriptions) ByToken(ctx context.Context, token, ip string) (*db.User, error) {
	if !tokenPattern.MatchString(token) {
		return nil, httpx.ErrNotFound
	}
	if !s.visitors.Take(ip) {
		return nil, httpx.ErrRateLimited
	}
	user, err := s.store.UserBySubscribeToken(ctx, token)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, httpx.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !s.users.Take(strconv.FormatInt(user.ID, 10)) {
		return nil, httpx.ErrRateLimited
	}
	return &user, nil
}

// SubscriptionQuery 是订阅地址的参数，均可为空。
type SubscriptionQuery struct {
	// Types 是节点协议，Filter 是节点名称的一部分或标签，都可以用 | 或逗号分隔多个，不区分全角半角
	Types, Filter string
}

// Subscription 是生成好的订阅。
type Subscription struct {
	Body        []byte
	ContentType string
}

// Render 生成订阅。用户不可用时返回一条说明原因的提示，使客户端显示原因而不是更新失败。
func (s *Subscriptions) Render(ctx context.Context, user *db.User, client subscribe.Client, query SubscriptionQuery) (Subscription, error) {
	settings := s.settings.Get()
	r := &subscribe.Request{
		User: user, Client: client, Template: s.templates.get(client.Format, settings), SiteName: settings.Site.Name,
		URL:          query.apply(settings.SubscribeURL(user.SubscribeToken)),
		ShowProtocol: settings.Subscribe.ShowProtocolInName, ShowTags: settings.Subscribe.ShowTagsInName,
	}
	now := time.Now()
	switch StatusOf(user, now) {
	case StatusActive:
		servers, err := s.Servers(ctx, user)
		if err != nil {
			return Subscription{}, err
		}
		total := len(servers)
		r.Servers = query.filter(servers)
		if settings.Subscribe.ShowInfoNodes && total > 0 {
			r.Notes = usageNotes(user, now)
		}
		if hidden := total - len(r.Servers); hidden > 0 {
			r.Notes = append(r.Notes, fmt.Sprintf("已按条件隐藏 %d 个节点", hidden))
		}
	case StatusNone:
		r.Notes = []string{"尚未购买套餐"}
	case StatusExpired:
		r.Notes = []string{"套餐已过期，请续费"}
	case StatusExhausted:
		r.Notes = []string{"流量已用完"}
	case StatusBanned:
		return Subscription{}, httpx.ErrNotFound
	default:
		panic("未知用户状态：" + string(StatusOf(user, now)))
	}
	body, contentType, err := r.Render()
	return Subscription{body, contentType}, err
}

func usageNotes(u *db.User, now time.Time) []string {
	notes := []string{"剩余流量：" + mailBytes(max(0, u.TrafficLimit-u.Upload-u.Download))}
	if u.NextResetAt != nil && u.NextResetAt.After(now) {
		notes = append(notes, fmt.Sprintf("距离下次重置：%d 天", int(math.Ceil(u.NextResetAt.Sub(now).Hours()/24))))
	}
	expire := "长期有效"
	if u.ExpiredAt != nil {
		expire = u.ExpiredAt.Local().Format(time.DateOnly)
	}
	return append(notes, "套餐到期："+expire)
}

// apply 把参数加到地址上，使客户端按同样的条件更新。
func (q SubscriptionQuery) apply(address string) string {
	params := url.Values{}
	if q.Types != "" {
		params.Set("types", q.Types)
	}
	if q.Filter != "" {
		params.Set("filter", q.Filter)
	}
	if address == "" || len(params) == 0 {
		return address
	}
	return address + "?" + params.Encode()
}

const maxFilterLength = 20

func (q SubscriptionQuery) filter(servers []db.Server) []db.Server {
	const separators = "|,｜，"
	split := func(s, separators string) (words []string) {
		for _, word := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return strings.ContainsRune(separators, r) }) {
			if word = strings.TrimSpace(word); word != "" {
				words = append(words, word)
			}
		}
		return words
	}
	// 名称和标签中可以有空格，协议中没有
	types, words := split(q.Types, separators+" "), split(q.Filter, separators)
	if slices.Contains(types, "all") {
		types = nil
	}
	if utf8.RuneCountInString(q.Filter) > maxFilterLength {
		words = nil
	}
	if len(types) == 0 && len(words) == 0 {
		return servers
	}
	protocols := make([]node.Protocol, len(types))
	for i, name := range types {
		protocols[i] = protocolAlias(name)
	}
	return slices.DeleteFunc(slices.Clone(servers), func(s db.Server) bool {
		matches := func(word string) bool {
			return strings.Contains(strings.ToLower(s.Name), word) ||
				slices.ContainsFunc(s.Tags, func(tag string) bool { return strings.EqualFold(tag, word) })
		}
		return len(types) > 0 && !slices.Contains(protocols, s.Protocol) || len(words) > 0 && !slices.ContainsFunc(words, matches)
	})
}

// protocolAlias 识别协议的其他常见名称。
func protocolAlias(name string) node.Protocol {
	switch name {
	case "hysteria2", "hy2":
		return node.Hysteria
	case "ss":
		return node.Shadowsocks
	case "v2ray":
		return node.VMess
	case "socks5":
		return node.Socks
	default:
		return node.Protocol(name)
	}
}
