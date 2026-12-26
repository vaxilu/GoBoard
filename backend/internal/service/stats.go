package service

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/singleflight"

	"goboard/internal/httpx"
	"goboard/internal/online"
	"goboard/internal/store"
	"goboard/internal/store/db"
)

// Stats 提供流量、收入与排行统计，日期都按服务器时区划分。
type Stats struct {
	store   *store.Store
	tracker *online.Tracker
	now     func() time.Time
	// flight 合并同时进行的相同排行查询，多个页面自动刷新时不会重复占用数据库
	flight singleflight.Group
}

func NewStats(s *store.Store, tracker *online.Tracker) *Stats {
	return &Stats{store: s, tracker: tracker, now: time.Now}
}

// statDays 是用户流量与审计日志的保留天数，包括今天。
const statDays = 90

func (s *Stats) since(days int) time.Time { return dateOf(s.now()).AddDate(0, 0, 1-days) }

// Range 检查请求中的统计范围。
func (s *Stats) Range(q DayQuery) (DayRange, error) { return q.resolve(s.now()) }

func (s *Stats) User(ctx context.Context, userID int64, days int) ([]db.UserTrafficRow, error) {
	return s.store.UserTraffic(ctx, db.UserTrafficParams{UserID: userID, Since: s.since(days)})
}

// Comparison 是本期截至当前的数值，以及上期截至同一时刻的数值。
type Comparison struct {
	Current  int64 `json:"current"`
	Previous int64 `json:"previous"`
}

// periods 是本期与用于比较的上期，都不含结束时刻。
type periods struct{ start, end, previousStart, previousEnd time.Time }

// dayPeriods 比较今天与昨天同一时刻之前。
func dayPeriods(now time.Time) periods {
	today, loc := dateOf(now), now.Location()
	yesterday := today.AddDate(0, 0, -1)
	return newPeriods(now, dayStart(today, loc), dayStart(yesterday, loc), yesterday)
}

// monthPeriods 比较本月与上月同一日期、同一时刻之前，上月没有这一天时比较整个上月。
func monthPeriods(now time.Time) periods {
	y, m, d := now.Date()
	loc := now.Location()
	return newPeriods(now, dayStart(time.Date(y, m, 1, 0, 0, 0, 0, time.UTC), loc),
		dayStart(time.Date(y, m-1, 1, 0, 0, 0, 0, time.UTC), loc), time.Date(y, m-1, d, 0, 0, 0, 0, time.UTC))
}

// newPeriods 的 day 是上期中与今天对应的日期。
func newPeriods(now, start, previousStart, day time.Time) periods {
	y, m, d := day.Date()
	same := time.Date(y, m, d, now.Hour(), now.Minute(), now.Second(), 0, now.Location())
	if same.After(start) {
		same = start
	}
	return periods{start, dayStart(dateOf(now).AddDate(0, 0, 1), now.Location()), previousStart, same}
}

func (p periods) compare(count func(from, to time.Time) (int64, error)) (c Comparison, err error) {
	if c.Current, err = count(p.start, p.end); err != nil {
		return c, err
	}
	c.Previous, err = count(p.previousStart, p.previousEnd)
	return c, err
}

const trendDays = 30

type Overview struct {
	// Today 是服务器时区的日期
	Today        time.Time
	TodayRevenue Comparison
	MonthRevenue Comparison
	// MonthCommission 是本月发放的佣金
	MonthCommission             Comparison
	NewUsers                    Comparison
	NewUsersDaily, TrafficDaily [trendDays]int64
	WaitingTickets              int64
	PendingCommissions          int64
	// PendingWithdrawals 是待审核的提现数
	PendingWithdrawals int64
	Users              db.UserTotalsRow
	OnlineUsers        int
	OnlineDevices      int
	Servers            int
	OnlineServers      int
	// TodayTraffic、MonthTraffic、TotalTraffic 是全站实际流量，TotalTraffic 为全部记录的合计
	TodayTraffic, MonthTraffic db.SiteTrafficRow
	TotalTraffic               db.TotalTrafficRow
}

// 夏令时切换日可能分成两段，两个区间的注册人数需要累加。
func (o *Overview) addNewUsers(day time.Time, count int64) {
	if day.Month() == o.Today.Month() {
		o.NewUsers.Current += count
	}
	if i := trendDays - 1 - int(o.Today.Sub(day)/(24*time.Hour)); i >= 0 {
		o.NewUsersDaily[i] += count
	}
}

func (s *Stats) Overview(ctx context.Context) (*Overview, error) {
	now := s.now()
	o := &Overview{Today: dateOf(now), OnlineUsers: s.tracker.OnlineUsers()}
	revenue := func(from, to time.Time) (int64, error) {
		return s.store.RevenueBetween(ctx, db.RevenueBetweenParams{FromTime: from, ToTime: to})
	}
	commission := func(from, to time.Time) (int64, error) {
		return s.store.CommissionBetween(ctx, db.CommissionBetweenParams{FromTime: from, ToTime: to})
	}
	var err error
	if o.TodayRevenue, err = dayPeriods(now).compare(revenue); err != nil {
		return nil, err
	}
	month := monthPeriods(now)
	if o.MonthRevenue, err = month.compare(revenue); err != nil {
		return nil, err
	}
	if o.MonthCommission, err = month.compare(commission); err != nil {
		return nil, err
	}
	o.NewUsers.Previous, err = s.store.CountNewUsers(ctx, db.CountNewUsersParams{FromTime: month.previousStart, ToTime: month.previousEnd})
	if err != nil {
		return nil, err
	}
	// 一次取齐本月与近 30 天，31 日时月初只计入本月合计。
	r := DayRange{From: o.Today.AddDate(0, 0, 1-max(o.Today.Day(), trendDays)), To: o.Today, loc: now.Location()}
	for _, span := range r.spans() {
		rows, err := s.store.DailyNewUsers(ctx, db.DailyNewUsersParams{OffsetSeconds: span.offset, FromTime: span.from, ToTime: span.to})
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			o.addNewUsers(row.Day, row.Count)
		}
	}
	if o.WaitingTickets, err = s.store.CountWaitingTickets(ctx); err != nil {
		return nil, err
	}
	if o.PendingCommissions, err = s.store.CountPendingCommissions(ctx); err != nil {
		return nil, err
	}
	if o.PendingWithdrawals, err = s.store.CountPendingWithdrawals(ctx); err != nil {
		return nil, err
	}
	if o.Users, err = s.store.UserTotals(ctx); err != nil {
		return nil, err
	}
	for _, devices := range s.tracker.DeviceCounts() {
		o.OnlineDevices += devices
	}
	servers, err := s.store.ListServers(ctx)
	if err != nil {
		return nil, err
	}
	o.Servers = len(servers)
	for _, server := range servers {
		if s.tracker.Server(ServiceID(&server)).State != online.Offline {
			o.OnlineServers++
		}
	}
	days, err := s.Traffic(ctx, r)
	if err != nil {
		return nil, err
	}
	for i, day := range days[len(days)-trendDays:] {
		o.TrafficDaily[i] = day.Upload + day.Download
	}
	for _, day := range days[len(days)-o.Today.Day():] {
		o.MonthTraffic.Upload += day.Upload
		o.MonthTraffic.Download += day.Download
	}
	o.TodayTraffic = days[len(days)-1]
	o.TotalTraffic, err = s.store.TotalTraffic(ctx)
	return o, err
}

// Traffic 返回每一天的全站实际流量，没有流量的日期为零。
func (s *Stats) Traffic(ctx context.Context, r DayRange) ([]db.SiteTrafficRow, error) {
	rows, err := s.store.SiteTraffic(ctx, db.SiteTrafficParams{FromDate: r.From, ToDate: r.To})
	if err != nil {
		return nil, err
	}
	days := make([]db.SiteTrafficRow, 0, r.days())
	for day := range r.each() {
		if len(rows) > 0 && rows[0].Date.Equal(day) {
			days, rows = append(days, rows[0]), rows[1:]
		} else {
			days = append(days, db.SiteTrafficRow{Date: day})
		}
	}
	return days, nil
}

// TrafficRank 是流量排行中的一项。
type TrafficRank struct {
	ID int64
	// Name 是节点名称或用户邮箱，节点已删除时为空
	Name  string
	Value int64
	// Compared 与 Previous 是 DayRange.comparable 的两段时间的流量，Previous 超出保留天数时为 nil
	Compared int64
	Previous *int64
}

// rankTraffic 给排行加上用于比较的流量，between 查询这些 ID 在一段时间内的流量。kept 之前的数据已经删除。
func (s *Stats) rankTraffic(r DayRange, kept time.Time, top []db.TopServersRow, between func(r DayRange, ids []int64) ([]db.ServersTrafficRow, error)) ([]TrafficRank, error) {
	if len(top) == 0 {
		return nil, nil
	}
	ids := make([]int64, len(top))
	for i, row := range top {
		ids[i] = row.ID
	}
	values := func(r DayRange) (map[int64]int64, error) {
		rows, err := between(r, ids)
		out := make(map[int64]int64, len(rows))
		for _, row := range rows {
			out[row.ID] = row.Value
		}
		return out, err
	}
	current, previous := r.comparable(dateOf(s.now()))
	compared, err := values(current)
	if err != nil {
		return nil, err
	}
	var before map[int64]int64
	if !previous.From.Before(kept) {
		if before, err = values(previous); err != nil {
			return nil, err
		}
	}
	ranks := make([]TrafficRank, len(top))
	for i, row := range top {
		ranks[i] = TrafficRank{ID: row.ID, Name: row.Name, Value: row.Value, Compared: compared[row.ID]}
		if before != nil {
			ranks[i].Previous = new(before[row.ID])
		}
	}
	return ranks, nil
}

// TopServers 返回实际流量最多的节点。
func (s *Stats) TopServers(ctx context.Context, r DayRange) ([]TrafficRank, error) {
	top, err := s.store.TopServers(ctx, db.TopServersParams{FromDate: r.From, ToDate: r.To})
	if err != nil {
		return nil, err
	}
	return s.rankTraffic(r, time.Time{}, top, func(r DayRange, ids []int64) ([]db.ServersTrafficRow, error) {
		return s.store.ServersTraffic(ctx, db.ServersTrafficParams{FromDate: r.From, ToDate: r.To, Ids: ids})
	})
}

// TopTrafficUsers 返回计入额度的流量最多的用户。
func (s *Stats) TopTrafficUsers(ctx context.Context, r DayRange) ([]TrafficRank, error) {
	kept := s.since(statDays)
	if r.From.Before(kept) {
		return nil, httpx.Invalidf("用户流量只保留最近 %d 天", statDays)
	}
	return s.once(ctx, "traffic", r, func(ctx context.Context) ([]TrafficRank, error) {
		rows, err := s.store.TopTrafficUsers(ctx, db.TopTrafficUsersParams{FromDate: r.From, ToDate: r.To})
		if err != nil {
			return nil, err
		}
		top := make([]db.TopServersRow, len(rows))
		for i, row := range rows {
			top[i] = db.TopServersRow(row)
		}
		return s.rankTraffic(r, kept, top, func(r DayRange, ids []int64) (out []db.ServersTrafficRow, err error) {
			rows, err := s.store.UsersTraffic(ctx, db.UsersTrafficParams{FromDate: r.From, ToDate: r.To, Ids: ids})
			for _, row := range rows {
				out = append(out, db.ServersTrafficRow(row))
			}
			return out, err
		})
	})
}

// TopInviters 返回带来注册用户最多的邀请人，以及他们在同一时间得到的佣金。
func (s *Stats) TopInviters(ctx context.Context, r DayRange) ([]db.TopInvitersRow, error) {
	return s.store.TopInviters(ctx, db.TopInvitersParams{FromTime: r.start(), ToTime: r.end()})
}

// TopPayers 返回付款最多的用户，不含已删除的用户。
func (s *Stats) TopPayers(ctx context.Context, r DayRange) ([]db.TopPayersRow, error) {
	return s.once(ctx, "payers", r, func(ctx context.Context) ([]db.TopPayersRow, error) {
		return s.store.TopPayers(ctx, db.TopPayersParams{FromTime: r.start(), ToTime: r.end()})
	})
}

// once 合并同时进行的相同查询。其中一个请求中断时，其他请求仍需要结果，因此查询不随请求取消。
func (s *Stats) once[T any](ctx context.Context, name string, r DayRange, query func(context.Context) (T, error)) (T, error) {
	v, err, _ := s.flight.Do(fmt.Sprint(name, r.From, r.To), func() (any, error) {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		return query(ctx)
	})
	if err != nil {
		var none T
		return none, err
	}
	return v.(T), nil
}

// Purge 删除过期的用户流量统计与审计日志。
func (s *Stats) Purge(ctx context.Context) error {
	before := s.since(statDays)
	for _, purge := range []func(context.Context, time.Time) (int64, error){s.store.PurgeUserStats, s.store.PurgeAuditLogs} {
		if err := deleteInBatches(func() (int64, error) { return purge(ctx, before) }); err != nil {
			return err
		}
	}
	return nil
}
