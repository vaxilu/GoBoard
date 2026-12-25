package service

import (
	"context"
	"math"
	"math/big"
	"slices"
	"time"

	"goboard/internal/billing"
	"goboard/internal/store/db"
)

// surplus 计算更换套餐时旧套餐的剩余价值。
type surplus struct {
	user *db.User
	// method 是用户当前套餐实际生效的重置方式，决定一个周期内有几份流量额度
	method ResetMethod
	// resets 是当前这段订阅开通之后被清零的用量，按发生顺序排列
	resets []db.ResetTrafficAfterRow
	now    time.Time
}

// surplusOf 计算用户在 now 时的折抵金额，返回参与折抵的订单。用户及其套餐必须已锁定。
func (o *Orders) surplusOf(ctx context.Context, q *db.Queries, user *LockedUser, now time.Time) (int64, []db.Order, error) {
	orders, err := q.LockSubscriptionOrders(ctx, &user.ID)
	if err != nil {
		return 0, nil, err
	}
	// 与开通时一样按服务器时区推算月份
	now = now.Local()
	chain := subscriptionChain(orders, now.Location())
	if len(chain) == 0 || user.Plan() == nil {
		return 0, nil, nil
	}
	s := surplus{
		user: &user.User, method: o.settings.Get().ResolveReset(ResetMethod(user.Plan().ResetMethod)), now: now,
	}
	if s.resets, err = q.ResetTrafficAfter(ctx, db.ResetTrafficAfterParams{UserID: user.ID, AfterID: chain[0].ResetLogID}); err != nil {
		return 0, nil, err
	}
	amount, sources := s.of(chain)
	return amount, sources, nil
}

// subscriptionChain 返回当前连续使用的这段订阅对应的订单。新购、更换套餐、转入或转出长期有效都会开始新的一段，
// 更早的订单已经用完或折抵过。付费的时间用完后，在赠送的时间内续费同样开始新的一段；
// 续费时没有接在原到期时间之后，而是从完成时起算的也是，如等待支付期间被换到其他套餐。
// orders 是用户已完成的订单，按完成顺序排列，不含流量重置包；loc 是推算月份的时区。
func subscriptionChain(orders []db.Order, loc *time.Location) []db.Order {
	start := 0
	var end time.Time
	for i := range orders {
		o := &orders[i]
		at := o.CompletedAt.In(loc)
		immediate := o.StartedAt != nil && !o.StartedAt.After(at)
		if o.Type != billing.OrderRenewal || immediate || o.Period == billing.Onetime || i > 0 && orders[i-1].Period == billing.Onetime || !at.Before(end) {
			start, end = i, at
		}
		end = billing.AddMonths(end, o.Period.Months())
	}
	return orders[start:]
}

// of 返回剩余价值和参与折抵的订单，chain 来自 subscriptionChain。
func (s surplus) of(chain []db.Order) (int64, []db.Order) {
	if len(chain) == 0 {
		return 0, nil
	}
	onetime := chain[0].Period == billing.Onetime
	// 管理员改动过有效期的类型时，订单与现状对不上，不折抵
	if onetime != (s.user.ExpiredAt == nil) {
		return 0, nil
	}
	// 礼品卡流量没有付过钱，不计入额度，用掉的部分也不计入已用
	paid := *s.user
	settleGift(&paid)
	paid.TrafficLimit -= paid.GiftTraffic
	s.user = &paid
	s.exclude(chain[0].CarriedTraffic)
	if onetime {
		used, _ := s.used(math.MinInt64, math.MaxInt64)
		return prorate(OrderValue(&chain[0]), s.user.TrafficLimit-used, s.user.TrafficLimit), chain
	}
	return s.periodic(chain), chain
}

// exclude 去掉开通这段订阅时带入的用量，它已在之前的套餐折抵时扣除，且一定在开通后第一次清零前的用量中。
func (s *surplus) exclude(carried int64) {
	if len(s.resets) > 0 {
		s.resets = slices.Clone(s.resets)
		s.resets[0].Used = max(0, s.resets[0].Used-carried)
		return
	}
	user := *s.user
	user.Upload, user.Download = max(0, user.Upload+user.Download-carried), 0
	s.user = &user
}

// periodic 逐单计算剩余价值再相加，每单按剩余时间与剩余流量各算一次，取较小值。
//
// 时间按付款购买的时长计算：各单从第一单完成时起首尾相接，赠送的时间都在最后，没有价值。因此延长有效期不改变剩余价值，
// 缩短后剩余的时间不足时，各单一起提前，先付款的先用完。
//
// 流量按每单实际开始的时刻划分，它随有效期的改动移动。按到期日重置时，重置的日期也同样移动，
// 因此每单内清零的用量与它的额度始终对应。
func (s surplus) periodic(chain []db.Order) int64 {
	type segment struct{ from, to, started time.Time }
	segments := make([]segment, len(chain))
	end := chain[0].CompletedAt.In(s.now.Location())
	for i := range chain {
		g := &segments[i]
		g.from, g.started = end, end
		if at := chain[i].StartedAt; at != nil {
			g.started = *at
		}
		end = billing.AddMonths(end, chain[i].Period.Months())
		g.to = end
	}
	paid := *s.user.ExpiredAt
	if at := s.user.PaidUntil; at != nil && at.Before(paid) {
		paid = *at
	}
	// 开通与记录完成时间之间可能跨秒，不算作缩短
	missing := end.Sub(paid)
	if missing < time.Minute {
		missing = 0
	}
	var amount, carried int64
	for i, g := range segments {
		value := OrderValue(&chain[i])
		part := s.left(value, g.from.Add(-missing), g.to.Add(-missing))
		if s.user.TrafficLimit > 0 {
			quota := s.quota(chain[i].Period.Months())
			// 每次用量都要算在某一单上，因此第一单包含它开始之前的，最后一单包含之后所有的
			from, until := int64(math.MinInt64), int64(math.MaxInt64)
			if i > 0 {
				from = g.started.Unix()
			}
			if i < len(segments)-1 {
				until = segments[i+1].started.Unix()
			}
			used, renewed := s.used(from, until)
			used += carried
			// 续费时清零会提前用到后面订单的额度，超出的部分计入下一单
			carried = max(0, min(used-quota, renewed+carried))
			part = min(part, prorate(value, quota-used, quota))
		}
		amount += part
	}
	return amount
}

// paidAfter 返回开通从 from 开始的一单之后，不含礼品卡天数的到期时间，没有兑换过天数时为 nil。
func (u *LockedUser) paidAfter(from time.Time, period billing.Period, now time.Time) *time.Time {
	// 只有接在原到期时间之后续费时，才包含原来的时间
	if u.PaidUntil == nil || period == billing.Onetime || !from.After(now) {
		return nil
	}
	paid := *u.PaidUntil
	if paid.After(from) {
		paid = from
	}
	if paid.Before(now) {
		paid = now
	}
	return addPeriod(paid, period)
}

// moveOrders 在到期时间改动后移动尚未开始的订单，users 中的 ExpiredAt 是新的到期时间，用户必须已锁定。
func moveOrders(ctx context.Context, q *db.Queries, users ...db.User) error {
	now := time.Now().UTC().Truncate(time.Second)
	orders, err := q.LockUpcomingOrders(ctx, db.LockUpcomingOrdersParams{Now: &now, Ids: userIDs(users)})
	if err != nil {
		return err
	}
	byUser := map[int64][]db.LockUpcomingOrdersRow{}
	for _, o := range orders {
		byUser[o.UserID] = append(byUser[o.UserID], o)
	}
	for _, u := range users {
		if u.ExpiredAt == nil {
			continue
		}
		upcoming := byUser[u.ID]
		periods := make([]billing.Period, len(upcoming))
		for i, o := range upcoming {
			periods[i] = o.Period
		}
		for i, start := range startsBefore(*u.ExpiredAt, periods, now) {
			if err := q.SetOrderStart(ctx, db.SetOrderStartParams{StartedAt: &start, ID: upcoming[i].ID}); err != nil {
				return err
			}
		}
	}
	return nil
}

// startsBefore 返回尚未开始、首尾相接并在 end 结束的各单开始的时间，不早于 now。
// 都从 end 减去累计的月数，因此与按到期日重置的日期一致；逐单推算会在月末漂移。
func startsBefore(end time.Time, periods []billing.Period, now time.Time) []time.Time {
	starts := make([]time.Time, len(periods))
	months := 0
	for i, period := range slices.Backward(periods) {
		months += period.Months()
		starts[i] = billing.AddMonths(end.Local(), -months).UTC()
		if starts[i].Before(now) {
			starts[i] = now
		}
	}
	return starts
}

// left 返回 value 按 from 到 to 之间剩余时间的比例折算的金额。
func (s surplus) left(value int64, from, to time.Time) int64 {
	now, start, end := s.now.Unix(), from.Unix(), to.Unix()
	return prorate(value, end-max(now, start), end-start)
}

// quota 返回若干个月内按重置方式总共能用的流量。
func (s surplus) quota(months int) int64 {
	var times int64
	switch s.method {
	case ResetNever:
		times = 1
	case ResetMonthlyFirst, ResetMonthlyAnniversary:
		times = int64(months)
	case ResetYearlyFirst, ResetYearlyAnniversary:
		times = int64(months+11) / 12
	case ResetSystem:
		panic("计算折抵前需要解析跟随系统的重置方式")
	default:
		panic("未知流量重置方式：" + string(s.method))
	}
	if s.user.TrafficLimit > math.MaxInt64/times {
		return math.MaxInt64
	}
	return s.user.TrafficLimit * times
}

// used 返回 from 之后到 to 为止用掉的流量，包括期间被清零的，其中 renewed 是因续费清零的。时间为 Unix 秒。
func (s surplus) used(from, to int64) (used, renewed int64) {
	for _, r := range s.resets {
		if at := r.CreatedAt.Unix(); from < at && at <= to {
			used += r.Used
			if ResetSource(r.Source) == ResetByOrder {
				renewed += r.Used
			}
		}
	}
	if now := s.now.Unix(); from <= now && now < to {
		used += s.user.Upload + s.user.Download
	}
	return used, renewed
}

// OrderValue 是用户为订单付出的金额，即折扣后的价格：在线支付、余额与折抵之和，扣除已退回余额的部分。
func OrderValue(o *db.Order) int64 { return o.Price - o.CouponDiscount - o.UserDiscount }

// prorate 返回 value × part ÷ total，向下取整，结果在 0 到 value 之间。
// 用大整数计算，流量的乘积会超出 int64。
func prorate(value, part, total int64) int64 {
	if part <= 0 || total <= 0 {
		return 0
	}
	v := new(big.Int).Mul(big.NewInt(value), big.NewInt(min(part, total)))
	return v.Div(v, big.NewInt(total)).Int64()
}
