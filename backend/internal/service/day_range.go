package service

import (
	"iter"
	"time"

	"goboard/internal/httpx"
)

// maxRangeDays 足够选择完整的一年，包括闰年。
const maxRangeDays = 366

// DayQuery 是请求中的统计范围：Days 大于 0 时为含今天在内的最近几天，否则为 From 到 To，两者都包含在内。
type DayQuery struct {
	Days     int
	From, To string
}

// DayRange 是一段自然日，首尾都包含在内。From、To 是以 UTC 零点表示的日期，与 stat_user 等表的 date 列相同；
// 对应的时刻按 loc 计算，夏令时切换的当天不是 24 小时。
type DayRange struct {
	From, To time.Time
	loc      *time.Location
}

// dateOf 返回 t 在其时区的日期。
func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// resolve 检查范围，now 的时区即划分日期的时区。
func (q DayQuery) resolve(now time.Time) (r DayRange, err error) {
	today := dateOf(now)
	r = DayRange{From: today.AddDate(0, 0, 1-q.Days), To: today, loc: now.Location()}
	if q.Days == 0 {
		var fromErr, toErr error
		r.From, fromErr = time.Parse(time.DateOnly, q.From)
		r.To, toErr = time.Parse(time.DateOnly, q.To)
		// 数据库不支持更早的时间
		if fromErr != nil || toErr != nil || r.From.Year() < 1000 {
			return r, httpx.Invalid("日期格式不正确")
		}
	}
	switch {
	case q.Days < 0 || r.days() > maxRangeDays:
		return r, httpx.Invalidf("时间范围应在 1 到 %d 天之间", maxRangeDays)
	case r.From.After(r.To):
		return r, httpx.Invalid("结束日期不能早于开始日期")
	case r.To.After(today):
		return r, httpx.Invalid("结束日期不能晚于今天")
	}
	return r, nil
}

func (r DayRange) days() int { return int(r.To.Sub(r.From)/(24*time.Hour)) + 1 }

// previous 返回紧接在前面、天数相同的范围。
func (r DayRange) previous() DayRange {
	return DayRange{From: r.From.AddDate(0, 0, -r.days()), To: r.From.AddDate(0, 0, -1), loc: r.loc}
}

// comparable 返回可以互相比较的两段时间：r 与它的前一段。最后一天是 today 时，今天还没有结束，两段都去掉最后一天；
// 只有今天一天时无法去掉，保持不变。
func (r DayRange) comparable(today time.Time) (current, previous DayRange) {
	previous = r.previous()
	if r.To.Equal(today) && r.days() > 1 {
		r.To, previous.To = r.To.AddDate(0, 0, -1), previous.To.AddDate(0, 0, -1)
	}
	return r, previous
}

// each 依次返回每一天。
func (r DayRange) each() iter.Seq[time.Time] {
	return func(yield func(time.Time) bool) {
		for day := r.From; !day.After(r.To) && yield(day); day = day.AddDate(0, 0, 1) {
		}
	}
}

// start、end 是范围开始和结束的时刻，不含 end。
func (r DayRange) start() time.Time { return dayStart(r.From, r.loc) }
func (r DayRange) end() time.Time   { return dayStart(r.To.AddDate(0, 0, 1), r.loc) }

// span 是与 UTC 相差固定秒数的一段时间，不含 to。
type span struct {
	from, to time.Time
	offset   int64
}

// spans 在夏令时切换的时刻把范围分开，每一段内可以用固定的时差换算日期。
func (r DayRange) spans() []span {
	var out []span
	for at, end := r.start(), r.end(); at.Before(end); {
		_, offset := at.Zone()
		next := end
		if _, change := at.ZoneBounds(); !change.IsZero() && change.Before(end) {
			next = change
		}
		out = append(out, span{at, next, int64(offset)})
		at = next
	}
	return out
}

// dayStart 返回 day 这一天在 loc 开始的时刻。部分地区在零点切换夏令时，当天可能没有零点或有两个零点。
func dayStart(day time.Time, loc *time.Location) time.Time {
	y, m, d := day.Date()
	at := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if at.Day() != d {
		// 零点被跳过，得到的是前一天的时刻
		_, change := at.ZoneBounds()
		return change
	}
	if change, _ := at.ZoneBounds(); !change.IsZero() {
		_, before := change.Add(-time.Second).Zone()
		_, after := at.Zone()
		if first := at.Add(time.Duration(after-before) * time.Second); first.Before(change) {
			return first
		}
	}
	return at
}
