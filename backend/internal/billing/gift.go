package billing

import (
	"database/sql/driver"
	"slices"
	"time"
)

// Periods 是优惠券限定的周期，以 JSON 数组存储，为空时不限定。
type Periods []Period

func (p *Periods) Scan(src any) error          { return scanJSON(src, p) }
func (p Periods) Value() (driver.Value, error) { return valueJSON(append(Periods{}, p...)) }

// PlanIDs 是限定的套餐，以 JSON 数组存储。套餐删除后保留其 ID，否则清空后会变成不限定。
type PlanIDs []int64

func (p *PlanIDs) Scan(src any) error          { return scanJSON(src, p) }
func (p PlanIDs) Value() (driver.Value, error) { return valueJSON(append(PlanIDs{}, p...)) }

// Allows 表示不限定套餐，或 id 在限定的套餐中。
func (p PlanIDs) Allows(id int64) bool { return len(p) == 0 || slices.Contains(p, id) }

// GiftReward 是礼品卡的一份奖励，零值的项表示没有。
type GiftReward struct {
	// Balance 单位分
	Balance int64 `json:"balance"`
	// Traffic 单位字节，用完为止
	Traffic int64 `json:"traffic"`
	// Days 延长有效期的天数
	Days    int32 `json:"days"`
	Devices int32 `json:"devices"`
	// ResetTraffic 清零已用流量
	ResetTraffic bool `json:"reset_traffic"`
}

func (r *GiftReward) Scan(src any) error          { return scanJSON(src, r) }
func (r GiftReward) Value() (driver.Value, error) { return valueJSON(r) }

// Plus 返回两份奖励之和。
func (r GiftReward) Plus(o GiftReward) GiftReward {
	return GiftReward{
		Balance: r.Balance + o.Balance, Traffic: r.Traffic + o.Traffic, Days: r.Days + o.Days, Devices: r.Devices + o.Devices,
		ResetTraffic: r.ResetTraffic || o.ResetTraffic,
	}
}

// Scale 按百分比放大或缩小各项数值，向下取整。
func (r GiftReward) Scale(percent int32) GiftReward {
	r.Balance = r.Balance * int64(percent) / 100
	r.Traffic = r.Traffic * int64(percent) / 100
	r.Days = int32(int64(r.Days) * int64(percent) / 100)
	r.Devices = int32(int64(r.Devices) * int64(percent) / 100)
	return r
}

// GiftPoolItem 是随机奖励中的一项，被抽中的概率与 Weight 成正比。
type GiftPoolItem struct {
	GiftReward
	Weight int32 `json:"weight"`
}

// GiftPool 是随机奖励池，兑换时抽取一项。
type GiftPool []GiftPoolItem

func (p *GiftPool) Scan(src any) error          { return scanJSON(src, p) }
func (p GiftPool) Value() (driver.Value, error) { return valueJSON(append(GiftPool{}, p...)) }

// TotalWeight 是各项权重之和。
func (p GiftPool) TotalWeight() (total int64) {
	for _, item := range p {
		total += int64(item.Weight)
	}
	return total
}

// Pick 返回序号 n 对应的奖励，n 应在 0 到权重之和之间，不含权重之和。
func (p GiftPool) Pick(n int64) GiftReward {
	for _, item := range p {
		if n -= int64(item.Weight); n < 0 {
			return item.GiftReward
		}
	}
	panic("随机数超出奖励池的权重之和")
}

// GiftRules 是礼品卡的兑换条件、次数限制与节日倍数，指针为 nil 表示不限。
type GiftRules struct {
	// NewUserDays 限定注册不超过这些天的用户
	NewUserDays *int32 `json:"new_user_days"`
	// PaidUsersOnly 限定付过款的用户
	PaidUsersOnly bool `json:"paid_users_only"`
	// InvitedOnly 限定有邀请人的用户
	InvitedOnly bool `json:"invited_only"`
	// PlanIDs 不为空时，用户正在使用的套餐必须在其中
	PlanIDs         PlanIDs `json:"plan_ids"`
	ExcludedPlanIDs PlanIDs `json:"excluded_plan_ids"`
	// MaxPerUser、CooldownHours 对同一模板的全部兑换码计算
	MaxPerUser    *int32 `json:"max_per_user"`
	CooldownHours *int32 `json:"cooldown_hours"`
	// InviterPercent 是邀请人得到的余额与流量的比例
	InviterPercent int32 `json:"inviter_percent"`
	// BonusPercent 是节日期间的奖励比例，200 即两倍；BonusFrom、BonusTo 为 nil 时不限定开始或结束时间
	BonusPercent *int32     `json:"bonus_percent"`
	BonusFrom    *time.Time `json:"bonus_from"`
	BonusTo      *time.Time `json:"bonus_to"`
}

func (r *GiftRules) Scan(src any) error { return scanJSON(src, r) }

func (r GiftRules) Value() (driver.Value, error) {
	r.PlanIDs, r.ExcludedPlanIDs = append(PlanIDs{}, r.PlanIDs...), append(PlanIDs{}, r.ExcludedPlanIDs...)
	return valueJSON(r)
}

// BonusAt 返回 now 时的奖励比例，不在节日期间为 100。
func (r *GiftRules) BonusAt(now time.Time) int32 {
	if r.BonusPercent == nil || r.BonusFrom != nil && now.Before(*r.BonusFrom) || r.BonusTo != nil && now.After(*r.BonusTo) {
		return 100
	}
	return *r.BonusPercent
}
