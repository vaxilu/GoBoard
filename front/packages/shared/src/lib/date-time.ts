import { I18n } from "./i18n"

export class DateTime {
  private static readonly formats = new Map<string, Intl.DateTimeFormat>()
  private static readonly date = {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  } as const

  static formatDate(iso: string): string {
    return DateTime.formatter(DateTime.date).format(new Date(iso))
  }

  static formatTime(iso: string): string {
    return DateTime.formatter({
      hour: "2-digit",
      minute: "2-digit",
      hourCycle: "h23",
    }).format(new Date(iso))
  }

  // day 为 2026-01-31 形式的日期，与时区无关
  static formatDay(day: string): string {
    return DateTime.formatter({ ...DateTime.date, timeZone: "UTC" }).format(
      new Date(day)
    )
  }

  static formatMonthDay(day: string): string {
    return DateTime.formatter({
      month: "2-digit",
      day: "2-digit",
      timeZone: "UTC",
    }).format(new Date(day))
  }

  // 浏览器所在时区的日期，offset 为相对今天的天数
  static localDay(offset = 0): string {
    const now = new Date()
    now.setDate(now.getDate() + offset)
    return DateTime.toInput(now.toISOString()).slice(0, 10)
  }

  // 浏览器所在时区某一天的零点，offset 为相对 day 的天数
  static dayStart(day: string, offset = 0): string {
    const date = new Date(`${day}T00:00`)
    date.setDate(date.getDate() + offset)
    return date.toISOString()
  }

  // 目标月份没有对应日期时取当月最后一天
  static addMonths(date: Date, months: number): Date {
    const result = new Date(date)
    result.setMonth(date.getMonth() + months)
    if (result.getDate() !== date.getDate()) result.setDate(0)
    return result
  }

  // 距离某个时间的天数，已经过去时为负数
  static daysUntil(iso: string, now = Date.now()): number {
    return (Date.parse(iso) - now) / 86_400_000
  }

  // 把每天重复的 HH:MM 从服务器时区换算到浏览器时区。两个 offset 均为与 UTC 相差的分钟数
  static localClock(
    time: string,
    serverOffset: number,
    localOffset = -new Date().getTimezoneOffset()
  ): string {
    const [hours = 0, minutes = 0] = time.split(":").map(Number)
    const shifted = hours * 60 + minutes + localOffset - serverOffset
    const total = ((shifted % 1440) + 1440) % 1440
    const pad = (value: number) => String(value).padStart(2, "0")
    return `${pad(Math.floor(total / 60))}:${pad(total % 60)}`
  }

  // datetime-local 输入框使用浏览器所在时区
  static toInput(iso: string | null): string {
    if (iso === null) return ""
    const date = new Date(iso)
    const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000)
    return local.toISOString().slice(0, 16)
  }

  // 输入框只精确到分钟，未修改时返回原值以保留秒
  static fromInput(text: string, original: string | null): string | null {
    if (text === DateTime.toInput(original)) return original
    return text === "" ? null : new Date(text).toISOString()
  }

  // 取最大的两级单位，为 0 的省略，如“3 天 4 小时”
  static uptime(seconds: number): string {
    const days = Math.floor(seconds / 86_400)
    const hours = Math.floor((seconds % 86_400) / 3600)
    const minutes = Math.floor((seconds % 3600) / 60)
    const unit = (unit: "day" | "hour" | "minute", value: number) =>
      I18n.number(value, { style: "unit", unit, unitDisplay: "long" })
    const parts =
      days > 0
        ? [unit("day", days), hours > 0 && unit("hour", hours)]
        : [
            hours > 0 && unit("hour", hours),
            (minutes > 0 || hours === 0) && unit("minute", minutes),
          ]
    return parts.filter(Boolean).join(" ")
  }

  private static formatter(
    options: Intl.DateTimeFormatOptions
  ): Intl.DateTimeFormat {
    const key = I18n.language + JSON.stringify(options)
    let format = DateTime.formats.get(key)
    if (!format) {
      format = new Intl.DateTimeFormat(I18n.language, options)
      DateTime.formats.set(key, format)
    }
    return format
  }
}
