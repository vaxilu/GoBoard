package node

import (
	"database/sql/driver"
	"slices"
	"strings"
	"time"

	"goboard/internal/httpx"
)

// MaxRatePercent 是倍率上限，即 1000 倍。
const MaxRatePercent = 100_000

// RateRange 是每天 [Start, End) 内生效的倍率，时间为服务器时区的 HH:MM，End 早于 Start 时跨零点。
type RateRange struct {
	Start       string `json:"start"`
	End         string `json:"end"`
	RatePercent int32  `json:"rate_percent"`
}

type RateRanges []RateRange

func (r *RateRanges) Scan(src any) error          { return jsonColumn{r}.Scan(src) }
func (r RateRanges) Value() (driver.Value, error) { return jsonColumn{r}.Value() }

const maxRateRanges = 24

// Normalize 按开始时间排序，拒绝互相重叠的时段。
func (r RateRanges) Normalize() (RateRanges, error) {
	if len(r) > maxRateRanges {
		return nil, httpx.Invalidf("倍率时段最多 %d 个", maxRateRanges)
	}
	r = append(RateRanges{}, r...)
	var used [24 * 60]bool
	for _, item := range r {
		start, okStart := minuteOfDay(item.Start)
		end, okEnd := minuteOfDay(item.End)
		if !okStart || !okEnd || start == end {
			return nil, httpx.Invalid("倍率时段的时间不正确")
		}
		if item.RatePercent < 0 || item.RatePercent > MaxRatePercent {
			return nil, httpx.Invalid("时段倍率应在 0 到 1000 倍之间")
		}
		for m := start; m != end; m = (m + 1) % len(used) {
			if used[m] {
				return nil, httpx.Invalid("倍率时段不能重叠")
			}
			used[m] = true
		}
	}
	slices.SortFunc(r, func(a, b RateRange) int { return strings.Compare(a.Start, b.Start) })
	return r, nil
}

// At 返回 t 时刻的倍率，不在任何时段内时为 base。
func (r RateRanges) At(t time.Time, base int32) int32 {
	now := t.Format("15:04")
	for _, item := range r {
		in := item.Start <= now && now < item.End
		if item.End < item.Start {
			in = item.Start <= now || now < item.End
		}
		if in {
			return item.RatePercent
		}
	}
	return base
}

// minuteOfDay 只接受两位小时的 HH:MM，使时间可以直接按文本比较。
func minuteOfDay(s string) (int, bool) {
	t, err := time.Parse("15:04", s)
	return t.Hour()*60 + t.Minute(), err == nil && len(s) == 5
}
