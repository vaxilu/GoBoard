// Package billing 定义套餐的计费周期与价格。
package billing

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"

	"goboard/internal/httpx"
)

// Period 是套餐的计费周期。
type Period string

const (
	Monthly     Period = "monthly"
	Quarterly   Period = "quarterly"
	HalfYearly  Period = "half_yearly"
	Yearly      Period = "yearly"
	TwoYearly   Period = "two_yearly"
	ThreeYearly Period = "three_yearly"
	// Onetime 购买后长期有效
	Onetime Period = "onetime"
	// ResetTraffic 是流量重置包，不改变到期时间
	ResetTraffic Period = "reset_traffic"
)

func (p Period) Valid() bool {
	switch p {
	case Monthly, Quarterly, HalfYearly, Yearly, TwoYearly, ThreeYearly, Onetime, ResetTraffic:
		return true
	default:
		return false
	}
}

// MaxAmount 是单个金额的上限，单位分。
const MaxAmount = 10_000_000_000

// Prices 是各周期的价格，单位分。没有的周期不出售，0 表示免费。
type Prices map[Period]int64

// UnmarshalJSON 把 null 当作不出售，否则会被解码成 0，也就是免费。
func (p *Prices) UnmarshalJSON(b []byte) error {
	var raw map[Period]*int64
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*p = make(Prices, len(raw))
	for period, amount := range raw {
		if amount != nil {
			(*p)[period] = *amount
		}
	}
	return nil
}

func (p Prices) MarshalJSON() ([]byte, error) {
	if p == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(map[Period]int64(p))
}

func (p Prices) Validate() error {
	for period, amount := range p {
		if !period.Valid() {
			return httpx.Invalid("计费周期不正确")
		}
		if amount < 0 || amount > MaxAmount {
			return httpx.Invalid("价格应在 0 到 1 亿元之间")
		}
	}
	return nil
}

func (p *Prices) Scan(src any) error          { return scanJSON(src, p) }
func (p Prices) Value() (driver.Value, error) { return valueJSON(p) }

// Tags 是套餐、公告的展示标签，以 JSON 数组存储。
type Tags []string

func (t *Tags) Scan(src any) error { return scanJSON(src, t) }

func (t Tags) Value() (driver.Value, error) {
	if t == nil {
		t = Tags{}
	}
	return valueJSON(t)
}

func scanJSON(src, dst any) error {
	b, ok := src.([]byte)
	if !ok {
		return fmt.Errorf("JSON 列类型不正确：%T", src)
	}
	return json.Unmarshal(b, dst)
}

func valueJSON(v any) (driver.Value, error) {
	b, err := json.Marshal(v)
	return string(b), err
}
