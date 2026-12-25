package service

import (
	"context"
	"sync"
	"time"

	"goboard/internal/billing"
	"goboard/internal/httpx"
	"goboard/internal/store/db"
)

// Availability 说明用户能否购买套餐的周期，不涉及流量重置包。
type Availability string

const (
	PlanAvailable  Availability = "available"
	PlanSoldOut    Availability = "sold_out"
	PlanNotForSale Availability = "not_for_sale"
	// PlanNotRenewable 表示用户正在使用该套餐，但它不支持续费
	PlanNotRenewable Availability = "not_renewable"
	// PlanChangeDisabled 表示套餐到期前不能换成其他套餐
	PlanChangeDisabled Availability = "change_disabled"
)

func (a Availability) err() error {
	switch a {
	case PlanAvailable:
		return nil
	case PlanSoldOut:
		return httpx.Conflict("该套餐已售罄")
	case PlanNotForSale:
		return httpx.Conflict("该套餐已停售，请选择其他套餐")
	case PlanNotRenewable:
		return httpx.Conflict("该套餐不支持续费，请选择其他套餐")
	case PlanChangeDisabled:
		return httpx.Conflict("当前套餐到期前不能更换套餐")
	default:
		panic("未知可售状态：" + string(a))
	}
}

// PlanOffer 是展示给某个用户或访客的套餐。
type PlanOffer struct {
	db.Plan
	Availability Availability
	// Remaining 是剩余名额，nil 表示不限
	Remaining *int64
	// Current 表示这是用户当前的套餐，过期后仍然是
	Current bool
	// Resettable 表示用户可以购买该套餐的流量重置包
	Resettable bool
	// active 表示用户的套餐尚未到期，onetime 表示它长期有效
	active, onetime bool
}

// OrderType 返回用户购买该周期时的订单类型。同一套餐在长期有效与周期之间互转也是更换套餐。
func (p *PlanOffer) OrderType(period billing.Period) billing.OrderType {
	switch {
	case period == billing.ResetTraffic:
		return billing.OrderResetTraffic
	case !p.active:
		return billing.OrderNew
	case p.Current && p.onetime == (period == billing.Onetime):
		return billing.OrderRenewal
	default:
		return billing.OrderChange
	}
}

// offer 判断 user 能否购买套餐，访客的 user 为 nil。occupied 是已占用的名额。
func (s *Settings) offer(plan db.Plan, occupied int64, user *db.User, now time.Time) PlanOffer {
	out := PlanOffer{Plan: plan}
	if plan.Capacity != nil {
		remaining := max(0, int64(*plan.Capacity)-occupied)
		out.Remaining = &remaining
	}
	if user != nil && user.PlanID != nil {
		out.onetime = user.ExpiredAt == nil
		out.active = out.onetime || user.ExpiredAt.After(now)
		out.Current = *user.PlanID == plan.ID
	}
	_, hasPackage := plan.Prices[billing.ResetTraffic]
	out.Resettable = out.Current && out.active && hasPackage
	switch {
	case out.Current && !plan.Renewable:
		out.Availability = PlanNotRenewable
	case out.Current && !plan.Visible && !out.active:
		out.Availability = PlanNotForSale
	case out.Current:
		out.Availability = PlanAvailable
	case !plan.Visible || !plan.Sellable:
		out.Availability = PlanNotForSale
	case out.active && !s.Subscribe.PlanChangeEnabled:
		out.Availability = PlanChangeDisabled
	case out.Remaining != nil && *out.Remaining == 0:
		out.Availability = PlanSoldOut
	default:
		out.Availability = PlanAvailable
	}
	return out
}

// listed 表示套餐可以出现在用户的套餐列表中，售罄等暂时不能购买的也会列出。
func (p *PlanOffer) listed() bool { return p.Current || p.Availability != PlanNotForSale }

// publicOffersTTL 是访客套餐列表的缓存时间。该接口无需登录，缓存避免大量访问时反复统计名额。
const publicOffersTTL = 5 * time.Second

// publicOffers 缓存访客看到的套餐列表。加载时持有锁，过期后只有一个请求查询数据库。
type publicOffers struct {
	mu     sync.Mutex
	until  time.Time
	offers []PlanOffer
}

// PublicOffers 返回访客可以看到的套餐，最多延迟几秒。
func (o *Orders) PublicOffers(ctx context.Context) ([]PlanOffer, error) {
	c := &o.public
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.until) {
		return c.offers, nil
	}
	offers, err := o.Offers(ctx, nil)
	if err == nil {
		c.offers, c.until = offers, time.Now().Add(publicOffersTTL)
	}
	return offers, err
}

// Offers 返回用户可以看到的套餐，访客的 user 为 nil。
func (o *Orders) Offers(ctx context.Context, user *db.User) ([]PlanOffer, error) {
	var current *int64
	if user != nil {
		current = user.PlanID
	}
	rows, err := o.store.ListPlansWithOccupancy(ctx, current)
	if err != nil {
		return nil, err
	}
	settings, now := o.settings.Get(), time.Now()
	offers := make([]PlanOffer, 0, len(rows))
	for _, row := range rows {
		if offer := settings.offer(row.Plan, row.Occupied, user, now); offer.listed() {
			offers = append(offers, offer)
		}
	}
	return offers, nil
}

func (o *Orders) Offer(ctx context.Context, user *db.User, planID int64) (*PlanOffer, error) {
	plan, err := o.store.PlanByID(ctx, planID)
	if err != nil {
		return nil, notFound(err)
	}
	occupied, err := o.store.PlanOccupancy(ctx, planID)
	if err != nil {
		return nil, notFound(err)
	}
	offer := o.settings.Get().offer(plan, occupied, user, time.Now())
	if !offer.listed() {
		return nil, httpx.ErrNotFound
	}
	return &offer, nil
}
