import { useState } from "react"

import { DateTime } from "../lib/date-time"
import { t } from "../lib/i18n"
import { DateField, SelectField } from "./fields"

// 含今天在内的最近几天，由接口按服务器的日期换算；或起止日期，均包含在内，形如 2026-01-31
export type DateRange = { days: number } | { from: string; to: string }

export class DateRanges {
  // 接口一次最多查询的天数
  private static readonly MAX_DAYS = 366

  // 写入地址栏的形式，如 30 或 2026-01-01_2026-01-31
  static format(range: DateRange): string {
    return "days" in range ? String(range.days) : `${range.from}_${range.to}`
  }

  static parse(text: string | null, fallback: DateRange): DateRange {
    if (/^\d{1,3}$/.test(text ?? "")) {
      const days = Number(text)
      return days >= 1 && days <= DateRanges.MAX_DAYS ? { days } : fallback
    }
    const dates = /^(\d{4}-\d\d-\d\d)_(\d{4}-\d\d-\d\d)$/.exec(text ?? "")
    if (!dates) return fallback
    const range = { from: dates[1]!, to: dates[2]! }
    return DateRanges.valid(range) ? range : fallback
  }

  // to 是结束日期时，最早可选的开始日期
  static earliest(to: string): string {
    return DateRanges.back(to, DateRanges.MAX_DAYS - 1)
  }

  static valid({ from, to }: { from: string; to: string }): boolean {
    return (
      !Number.isNaN(Date.parse(from)) &&
      !Number.isNaN(Date.parse(to)) &&
      from <= to &&
      from >= DateRanges.earliest(to)
    )
  }

  // today 是服务器的日期
  static bounds(
    range: DateRange,
    today: string
  ): { from: string; to: string } {
    if (!("days" in range)) return range
    return { from: DateRanges.back(today, range.days - 1), to: today }
  }

  private static back(day: string, days: number): string {
    return new Date(Date.parse(day) - days * 86_400_000)
      .toISOString()
      .slice(0, 10)
  }
}

// 统计图表上方的时间范围：常用天数或自定义起止日期。today 是服务器的日期，不能选择更晚的日期
export function DateRangeField({
  label,
  presets,
  value,
  today = DateTime.localDay(),
  onChange,
}: {
  label: string
  // 常用天数，1 为今天
  presets: number[]
  value: DateRange
  today?: string
  onChange: (range: DateRange) => void
}) {
  const bounds = DateRanges.bounds(value, today)
  const preset =
    "days" in value && presets.includes(value.days) ? value.days : undefined
  // 正在修改的日期，保留到 value 与它一致。value 可能晚几次渲染才更新，期间换回旧的日期会打断键盘输入；
  // 两个日期还不能组成有效范围时不提交，等另一个也修改后一起生效
  const [draft, setDraft] = useState<{ from: string; to: string }>()
  if (draft && DateRanges.format(draft) === DateRanges.format(value)) {
    setDraft(undefined)
  }
  const { from, to } = draft ?? bounds

  function edit(range: { from: string; to: string }) {
    setDraft(range)
    if (DateRanges.valid(range)) onChange(range)
  }

  return (
    <div className="grid grid-cols-2 gap-3 sm:flex sm:flex-wrap">
      <SelectField
        label={label}
        fieldClassName="max-sm:col-span-2 sm:w-44"
        value={preset ?? ""}
        onChange={({ target }) => {
          setDraft(undefined)
          onChange(
            target.value === "" ? bounds : { days: Number(target.value) }
          )
        }}
      >
        {presets.map((days) => (
          <option key={days} value={days}>
            {days === 1 ? t("今天") : t("近 {{count}} 天", { count: days })}
          </option>
        ))}
        <option value="">{t("自定义")}</option>
      </SelectField>
      {preset === undefined && (
        <>
          <DateField
            label={t("开始日期")}
            min={DateRanges.earliest(to)}
            max={to}
            value={from}
            onChange={(day) => day && edit({ from: day, to })}
          />
          <DateField
            label={t("结束日期")}
            max={today}
            value={to}
            onChange={(day) => day && edit({ from, to: day })}
          />
        </>
      )}
    </div>
  )
}
