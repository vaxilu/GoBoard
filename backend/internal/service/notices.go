package service

import (
	"context"
	"database/sql"
	"slices"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Notices 管理公告。
type Notices struct {
	store *store.Store
}

func NewNotices(s *store.Store) *Notices { return &Notices{store: s} }

type NoticeInput struct {
	Title    string       `json:"title"`
	Content  string       `json:"content"`
	ImageURL string       `json:"image_url"`
	Tags     billing.Tags `json:"tags"`
	Popup    bool         `json:"popup"`
	Visible  bool         `json:"visible"`
}

const maxNoticeTags = 10

func (in *NoticeInput) normalize() error {
	if err := normalizeArticle(&in.Title, &in.Content); err != nil {
		return err
	}
	if err := normalizeImageURL("公告图片", &in.ImageURL); err != nil {
		return err
	}
	if len(in.Tags) > maxNoticeTags {
		return httpx.Invalidf("标签最多 %d 个", maxNoticeTags)
	}
	for i := range in.Tags {
		if err := requireText("标签", &in.Tags[i], 20); err != nil {
			return err
		}
	}
	return nil
}

func (n *Notices) Get(ctx context.Context, id int64) (db.Notice, error) {
	row, err := n.store.NoticeByID(ctx, id)
	return row, notFound(err)
}

func (n *Notices) Create(ctx context.Context, in NoticeInput) (id int64, err error) {
	if err := in.normalize(); err != nil {
		return 0, err
	}
	err = n.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		id, err = q.CreateNotice(ctx, db.CreateNoticeParams{
			Title: in.Title, Content: in.Content, ImageUrl: in.ImageURL, Tags: in.Tags, Popup: in.Popup, Visible: in.Visible,
		})
		return err
	})
	return id, err
}

func (n *Notices) Update(ctx context.Context, id int64, in NoticeInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return affected(n.store.UpdateNotice(ctx, db.UpdateNoticeParams{
		Title: in.Title, Content: in.Content, ImageUrl: in.ImageURL, Tags: in.Tags, Popup: in.Popup, Visible: in.Visible, ID: id,
	}))
}

func (n *Notices) SetVisible(ctx context.Context, id int64, visible bool) error {
	return affected(n.store.SetNoticeVisible(ctx, db.SetNoticeVisibleParams{Visible: visible, ID: id}))
}

func (n *Notices) Delete(ctx context.Context, id int64) error {
	return affected(n.store.DeleteNotice(ctx, id))
}

// Sort 按 ids 的顺序排列公告，ids 必须包含全部公告。
func (n *Notices) Sort(ctx context.Context, ids []int64) error {
	return n.store.Tx(ctx, func(_ *sql.Tx, q *db.Queries) error {
		existing, err := q.LockNotices(ctx)
		if err != nil {
			return err
		}
		if !slices.Equal(slices.Sorted(slices.Values(ids)), existing) {
			return httpx.Conflict("公告列表已变化，请刷新后重试")
		}
		for i, id := range ids {
			if err := q.UpdateNoticeSort(ctx, db.UpdateNoticeSortParams{Sort: int32(i + 1), ID: id}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Visible 分页返回用户能看到的公告。
func (n *Notices) Visible(ctx context.Context, page httpx.Page) ([]db.VisibleNoticesRow, int64, error) {
	total, err := n.store.CountVisibleNotices(ctx)
	if err != nil {
		return nil, 0, err
	}
	rows, err := n.store.VisibleNotices(ctx, db.VisibleNoticesParams{Limit: page.Limit, Offset: page.Offset})
	return rows, total, err
}

// Popups 返回需要弹出的公告，只含最近更新的几条，避免新用户逐条看完全部历史公告。
func (n *Notices) Popups(ctx context.Context) ([]db.PopupNoticesRow, error) {
	return n.store.PopupNotices(ctx)
}

// VisibleByID 返回用户能看到的一条公告，隐藏的公告视为不存在。
func (n *Notices) VisibleByID(ctx context.Context, id int64) (db.Notice, error) {
	row, err := n.store.VisibleNotice(ctx, id)
	return row, notFound(err)
}
