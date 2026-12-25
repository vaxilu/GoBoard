package service

import (
	"context"
	"io"
	"slices"
	"strconv"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// Export 检查范围并返回写出 CSV 的函数。withSubscribeURL 决定是否包含订阅地址，持有它即可使用该账号。
func (u *Users) Export(ctx context.Context, scope UserScope, settings *Settings, withSubscribeURL bool) (func(io.Writer, httpx.Translate) error, error) {
	if err := scope.normalize(); err != nil {
		return nil, err
	}
	where, err := u.where(&scope)
	if err != nil {
		return nil, err
	}
	if withSubscribeURL && settings.SubscribeURL("") == "" {
		return nil, httpx.Invalid("请先在系统设置中填写用户端网址")
	}
	return func(w io.Writer, translate httpx.Translate) error {
		out, err := newCSV(w)
		if err != nil {
			return err
		}
		header := []httpx.Term{
			httpx.Term("用户 ID"), httpx.Term("邮箱"), httpx.Term("状态"), httpx.Term("套餐"), httpx.Term("流量额度（GB）"), httpx.Term("已用流量（GB）"),
			httpx.Term("剩余流量（GB）"), httpx.Term("到期时间"), httpx.Term("余额"), httpx.Term("佣金余额"), httpx.Term("注册时间"), httpx.Term("备注"),
		}
		if withSubscribeURL {
			header = append(header, httpx.Term("订阅地址"))
		}
		cells := make([]string, len(header))
		for i, term := range header {
			cells[i] = translate(term)
		}
		if err := out.row(cells...); err != nil {
			return err
		}
		return u.each(ctx, where, func(rows []db.UsersWithPlanRow) error {
			for i := range rows {
				cells := exportCells(&rows[i], translate)
				if withSubscribeURL {
					cells = append(cells, settings.SubscribeURL(rows[i].User.SubscribeToken))
				}
				if err := out.row(cells...); err != nil {
					return err
				}
			}
			return out.finish()
		})
	}, nil
}

// each 按 ID 升序分批读取符合条件的用户。
func (u *Users) each(ctx context.Context, where sqlCondition, fn func([]db.UsersWithPlanRow) error) error {
	var after int64
	for {
		ids, err := queryIDs(ctx, u.store.DB, "SELECT user.id FROM user WHERE user.id > ? AND "+where.text+" ORDER BY user.id LIMIT ?",
			slices.Concat([]any{after}, where.args, []any{batchSize})...)
		if err != nil {
			return err
		}
		rows, err := u.store.UsersWithPlan(ctx, ids)
		if err != nil {
			return err
		}
		if err := fn(rows); err != nil || len(ids) < batchSize {
			return err
		}
		after = ids[len(ids)-1]
	}
}

func exportCells(row *db.UsersWithPlanRow, translate httpx.Translate) []string {
	user := &row.User
	used := user.Upload + user.Download
	expiry := ""
	if user.PlanID != nil {
		expiry = csvTime(user.ExpiredAt, translate(httpx.Term("长期有效")))
	}
	return []string{
		strconv.FormatInt(user.ID, 10), user.Email, translate(StatusOf(user, time.Now()).label()), row.PlanName,
		csvGigabytes(user.TrafficLimit), csvGigabytes(used), csvGigabytes(max(0, user.TrafficLimit-used)), expiry,
		csvMoney(user.Balance), csvMoney(user.CommissionBalance), csvTime(&user.CreatedAt, ""), user.Remarks,
	}
}
