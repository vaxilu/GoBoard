package service

import (
	"context"
	"io"
	"strconv"
	"time"

	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// RevenueDay 是一天的收入与佣金，金额单位为分。收入是当天实际到账的付款，包括手续费和存入用户余额的部分；
// 用余额支付时没有新的到账，不计入。佣金按发放的时间计算。
type RevenueDay struct {
	Date                        time.Time
	Revenue, RevenueCount       int64
	Commission, CommissionCount int64
}

// Revenue 返回每一天的收入与佣金，没有数据的日期为零。
func (s *Stats) Revenue(ctx context.Context, r DayRange) ([]RevenueDay, error) {
	days := make([]RevenueDay, 0, r.days())
	for day := range r.each() {
		days = append(days, RevenueDay{Date: day})
	}
	of := func(day time.Time) *RevenueDay { return &days[int(day.Sub(r.From)/(24*time.Hour))] }
	for _, span := range r.spans() {
		revenue, err := s.store.DailyRevenue(ctx, db.DailyRevenueParams{OffsetSeconds: span.offset, FromTime: span.from, ToTime: span.to})
		if err != nil {
			return nil, err
		}
		// 切换夏令时的当天分在两段中，需要累加
		for _, row := range revenue {
			day := of(row.Day)
			day.Revenue += row.Amount
			day.RevenueCount += row.Count
		}
		commission, err := s.store.DailyCommission(ctx, db.DailyCommissionParams{OffsetSeconds: span.offset, FromTime: span.from, ToTime: span.to})
		if err != nil {
			return nil, err
		}
		for _, row := range commission {
			day := of(row.Day)
			day.Commission += row.Amount
			day.CommissionCount += row.Count
		}
	}
	return days, nil
}

// ExportRevenue 返回写出 CSV 的函数，每天一行。
func (s *Stats) ExportRevenue(ctx context.Context, r DayRange) (func(io.Writer, httpx.Translate) error, error) {
	days, err := s.Revenue(ctx, r)
	if err != nil {
		return nil, err
	}
	return func(w io.Writer, translate httpx.Translate) error {
		out, err := newCSV(w)
		if err != nil {
			return err
		}
		if err := out.row(translate(httpx.Term("日期")), translate(httpx.Term("收入")), translate(httpx.Term("收款笔数")),
			translate(httpx.Term("佣金")), translate(httpx.Term("佣金笔数"))); err != nil {
			return err
		}
		for _, day := range days {
			if err := out.row(day.Date.Format(time.DateOnly), csvMoney(day.Revenue), strconv.FormatInt(day.RevenueCount, 10),
				csvMoney(day.Commission), strconv.FormatInt(day.CommissionCount, 10)); err != nil {
				return err
			}
		}
		return out.finish()
	}, nil
}
