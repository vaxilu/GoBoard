package service

import (
	"context"
	"io"
	"slices"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// ResetLogFilter 筛选流量重置日志，零值表示不限，To 不含在内。
type ResetLogFilter struct {
	UserID   *int64
	Email    string
	Source   ResetSource
	From, To *time.Time
}

var resetSources = []ResetSource{ResetScheduled, ResetByAdmin, ResetByOrder, ResetByGift, ResetByPackage}

// params 返回查询参数，条件不可能匹配任何记录时 ok 为 false。
func (f *ResetLogFilter) params() (p db.ListResetLogsParams, ok bool, err error) {
	if f.Source != "" && !slices.Contains(resetSources, f.Source) {
		return p, false, httpx.Invalid("重置来源不正确")
	}
	p = db.ListResetLogsParams{UserID: f.UserID, Source: string(f.Source), FromTime: f.From, ToTime: f.To}
	if f.Email != "" {
		if p.Pattern, ok = emailPattern(f.Email); !ok {
			return p, false, nil
		}
	}
	return p, true, nil
}

// Logs 返回一页流量重置日志，新的在前。
func (r *Resets) Logs(ctx context.Context, f ResetLogFilter, page httpx.Page) ([]db.ListResetLogsRow, int64, error) {
	p, ok, err := f.params()
	if err != nil || !ok {
		return nil, 0, err
	}
	var total int64
	if p.Pattern == "" {
		total, err = r.store.CountResetLogs(ctx, db.CountResetLogsParams{
			UserID: p.UserID, Source: p.Source, FromTime: p.FromTime, ToTime: p.ToTime,
		})
	} else {
		total, err = r.store.CountResetLogsByEmail(ctx, db.CountResetLogsByEmailParams{
			Pattern: p.Pattern, UserID: p.UserID, Source: p.Source, FromTime: p.FromTime, ToTime: p.ToTime,
		})
	}
	if err != nil || total <= int64(page.Offset) {
		return nil, total, err
	}
	p.Limit, p.Offset = page.Limit, page.Offset
	if p.Pattern == "" || total > maxLogsFromUsers {
		rows, err := r.store.ListResetLogs(ctx, p)
		return rows, total, err
	}
	matched, err := r.store.ListResetLogsByEmail(ctx, db.ListResetLogsByEmailParams(p))
	rows := make([]db.ListResetLogsRow, len(matched))
	for i, row := range matched {
		rows[i] = db.ListResetLogsRow(row)
	}
	return rows, total, err
}

// maxLogsFromUsers 是按邮箱筛选时先查用户的日志数上限。日志更多时，从最新的日志开始查找很快就够一页，
// 先查用户则要读出全部匹配的日志再排序。
const maxLogsFromUsers = 10_000

// LogStats 返回最近 days 天各来源的重置次数。
func (r *Resets) LogStats(ctx context.Context, days int) (map[ResetSource]int64, error) {
	rows, err := r.store.ResetLogStats(ctx, time.Now().UTC().AddDate(0, 0, -days))
	if err != nil {
		return nil, err
	}
	out := map[ResetSource]int64{}
	for _, source := range resetSources {
		out[source] = 0
	}
	for _, row := range rows {
		out[ResetSource(row.Source)] = row.Count
	}
	return out, nil
}

// ExportLogs 检查筛选条件并返回写出 CSV 的函数。
func (r *Resets) ExportLogs(ctx context.Context, f ResetLogFilter) (func(io.Writer, httpx.Translate) error, error) {
	p, ok, err := f.params()
	if err != nil {
		return nil, err
	}
	return func(w io.Writer, translate httpx.Translate) error {
		out, err := newCSV(w)
		if err != nil {
			return err
		}
		if err := out.row(
			translate(httpx.Term("重置时间")), translate(httpx.Term("邮箱")), translate(httpx.Term("来源")), translate(httpx.Term("清除的上传（GB）")),
			translate(httpx.Term("清除的下载（GB）")), translate(httpx.Term("操作人")), translate(httpx.Term("原因")),
		); err != nil || !ok {
			return firstError(err, out.finish())
		}
		p.Limit = batchSize
		for {
			rows, err := r.store.ListResetLogs(ctx, p)
			if err != nil {
				return err
			}
			for i := range rows {
				l := &rows[i]
				if err := out.row(
					csvTime(&l.CreatedAt, ""), l.Email, translate(ResetSource(l.Source).label()), csvGigabytes(l.Upload), csvGigabytes(l.Download),
					l.OperatorEmail, l.Note,
				); err != nil {
					return err
				}
				p.BeforeID = &l.ID
			}
			if err := out.finish(); err != nil || len(rows) < batchSize {
				return err
			}
		}
	}, nil
}

// label 是重置来源在导出文件中的名称。
func (s ResetSource) label() httpx.Term {
	switch s {
	case ResetScheduled:
		return httpx.Term("自动重置")
	case ResetByAdmin:
		return httpx.Term("管理员")
	case ResetByOrder:
		return httpx.Term("订单")
	case ResetByGift:
		return httpx.Term("礼品卡")
	case ResetByPackage:
		return httpx.Term("流量重置包")
	default:
		return httpx.Term(s)
	}
}
