package service

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Knowledge 管理知识库文章。
type Knowledge struct {
	store    *store.Store
	settings *SettingsStore
}

func NewKnowledge(s *store.Store, settings *SettingsStore) *Knowledge {
	return &Knowledge{store: s, settings: settings}
}

type KnowledgeInput struct {
	Language string `json:"language"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Body     string `json:"body"`
	Visible  bool   `json:"visible"`
}

func (in *KnowledgeInput) normalize(settings *Settings) error {
	if !httpx.SupportedLanguage(in.Language) {
		return httpx.Invalid("不支持该语言")
	}
	if err := requireText("分类", &in.Category, 64); err != nil {
		return err
	}
	if err := normalizeArticle(&in.Title, &in.Body); err != nil {
		return err
	}
	body := articleBody(in.Body)
	if body.needsSubscribeURL() && settings.SubscribeURL("") == "" {
		return httpx.Invalid("内容使用了订阅地址变量，请先在系统设置中填写用户端网址")
	}
	return body.validate()
}

func (k *Knowledge) Get(ctx context.Context, id int64) (db.Knowledge, error) {
	row, err := k.store.KnowledgeByID(ctx, id)
	return row, notFound(err)
}

func (k *Knowledge) Create(ctx context.Context, in KnowledgeInput) (id int64, err error) {
	if err := in.normalize(k.settings.Get()); err != nil {
		return 0, err
	}
	err = k.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		// 新文章的排序取自现有文章的最大值，先锁定它们，使同时新建的文章逐个计算
		if _, err := q.LockKnowledge(ctx); err != nil {
			return err
		}
		id, err = q.CreateKnowledge(ctx, db.CreateKnowledgeParams{
			Language: in.Language, Category: in.Category, Title: in.Title, Body: in.Body,
			PublicBody: string(articleBody(in.Body).public("\n")), Visible: in.Visible,
		})
		return err
	})
	return id, err
}

func (k *Knowledge) Update(ctx context.Context, id int64, in KnowledgeInput) error {
	if err := in.normalize(k.settings.Get()); err != nil {
		return err
	}
	return affected(k.store.UpdateKnowledge(ctx, db.UpdateKnowledgeParams{
		Language: in.Language, Category: in.Category, Title: in.Title, Body: in.Body,
		PublicBody: string(articleBody(in.Body).public("\n")), Visible: in.Visible, ID: id,
	}))
}

func (k *Knowledge) SetVisible(ctx context.Context, id int64, visible bool) error {
	return affected(k.store.SetKnowledgeVisible(ctx, db.SetKnowledgeVisibleParams{Visible: visible, ID: id}))
}

func (k *Knowledge) Delete(ctx context.Context, id int64) error {
	return affected(k.store.DeleteKnowledge(ctx, id))
}

// Sort 按 ids 的顺序排列文章，ids 必须包含全部文章。
func (k *Knowledge) Sort(ctx context.Context, ids []int64) error {
	return k.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockKnowledge(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("文章列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdateKnowledgeSort(ctx, db.UpdateKnowledgeSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

const maxSearch = 100

// Search 返回用户能看到的文章及其实际语言，query 匹配标题和该用户能看到的正文。
// 没有 language 的文章时依次尝试 en-US（中文除外）、zh-CN 和排在最前的文章的语言，与 query 是否匹配无关。
func (k *Knowledge) Search(ctx context.Context, user *db.User, language, query string) (string, []db.SearchKnowledgeRow, error) {
	if !httpx.SupportedLanguage(language) {
		return "", nil, httpx.Invalid("不支持该语言")
	}
	query = strings.TrimSpace(query)
	if !utf8.ValidString(query) || utf8.RuneCountInString(query) > maxSearch {
		return "", nil, httpx.Invalidf("搜索内容不能超过 %d 个字符", maxSearch)
	}
	available, err := k.store.KnowledgeLanguages(ctx)
	if err != nil {
		return "", nil, err
	}
	candidates := []string{language}
	if !strings.HasPrefix(language, "zh-") {
		candidates = append(candidates, "en-US")
	}
	for _, candidate := range slices.Concat(candidates, []string{"zh-CN"}, available) {
		if slices.Contains(available, candidate) {
			language = candidate
			break
		}
	}
	params := db.SearchKnowledgeParams{Language: language, Pattern: "%" + likeEscaper.Replace(query) + "%"}
	if subscribed(user) {
		params.Subscribed = 1
	}
	rows, err := k.store.SearchKnowledge(ctx, params)
	return language, rows, err
}

// Read 返回用户能看到的一篇文章，正文已去掉无权查看的段落并替换变量。隐藏的文章视为不存在。
func (k *Knowledge) Read(ctx context.Context, user *db.User, id int64) (db.Knowledge, error) {
	row, err := k.store.VisibleKnowledge(ctx, id)
	if err != nil {
		return db.Knowledge{}, notFound(err)
	}
	s := k.settings.Get()
	row.Body = articleBody(row.Body).render(s.Site.Name, s.SubscribeURL(user.SubscribeToken), subscribed(user))
	return row, nil
}

// subscribed 判断能否查看受限内容，流量用尽不影响查看。
func subscribed(user *db.User) bool {
	switch status := StatusOf(user, time.Now()); status {
	case StatusActive, StatusExhausted:
		return true
	case StatusNone, StatusExpired, StatusBanned:
		return false
	default:
		panic("未知用户状态：" + string(status))
	}
}
