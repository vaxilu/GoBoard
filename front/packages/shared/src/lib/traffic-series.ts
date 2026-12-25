import { DateTime } from "./date-time"

export interface TrafficDay {
  date: string
  upload: number
  download: number
  charged?: number
}

export class DaySeries {
  // 接口不返回没有数据的日期，这里用 empty 补齐。服务端与浏览器的“今天”可能差一天，以较晚的为准
  static fill<T extends { date: string }>(
    items: T[],
    days: number,
    empty: (date: string) => T,
    today = DateTime.localDay()
  ): T[] {
    const byDate = new Map(items.map((item) => [item.date, item]))
    const last = items.at(-1)?.date ?? today
    const end = Date.parse(last > today ? last : today)
    return Array.from({ length: days }, (_, index) => {
      const date = new Date(end - (days - 1 - index) * 86_400_000)
        .toISOString()
        .slice(0, 10)
      return byDate.get(date) ?? empty(date)
    })
  }
}

export class TrafficSeries {
  static fill(items: TrafficDay[], days: number, today?: string): TrafficDay[] {
    return DaySeries.fill(
      items,
      days,
      (date) => ({ date, upload: 0, download: 0 }),
      today
    )
  }
}
