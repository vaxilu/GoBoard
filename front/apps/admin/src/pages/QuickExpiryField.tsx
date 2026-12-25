import { Button } from "@goboard/shared/components/button"
import { DateTimeField } from "@goboard/shared/components/fields"
import { DateTime } from "@goboard/shared/lib/date-time"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useRef, useState } from "react"

const choices = [
  { label: msg("1 周"), extended: msg("延长 1 周"), days: 7, months: 0 },
  { label: msg("1 个月"), extended: msg("延长 1 个月"), days: 0, months: 1 },
  { label: msg("3 个月"), extended: msg("延长 3 个月"), days: 0, months: 3 },
]

// 可以快捷填写为从现在起一段时间之后的到期时间。permanent 表示可以留空，即长期有效；
// extend 表示 defaultIso 还没有到时，从它开始延长
export function QuickExpiryField({
  permanent = false,
  extend = false,
  ...props
}: {
  label: string
  name: string
  defaultIso?: string | null
  required?: boolean
  permanent?: boolean
  extend?: boolean
}) {
  const input = useRef<HTMLInputElement>(null)
  const [base] = useState(() =>
    extend && props.defaultIso && DateTime.daysUntil(props.defaultIso) > 0
      ? new Date(props.defaultIso)
      : undefined
  )
  return (
    <div className="grid min-w-0 content-start gap-2">
      <DateTimeField ref={input} {...props} />
      <div
        role="group"
        aria-label={t("快捷填写{{field}}", { field: props.label })}
        className="flex flex-wrap gap-2"
      >
        {choices.map(({ label, extended, days, months }) => (
          <Button
            key={label}
            size="sm"
            variant="outline"
            onClick={() => {
              const date = DateTime.addMonths(base ?? new Date(), months)
              date.setDate(date.getDate() + days)
              input.current!.value = DateTime.toInput(date.toISOString())
            }}
          >
            {t(base ? extended : label)}
          </Button>
        ))}
        <Button
          size="sm"
          variant="outline"
          onClick={() => {
            // 已填写日期时保留日期，否则为今天
            const day = input.current!.value.slice(0, 10) || DateTime.localDay()
            input.current!.value = `${day}T23:59`
          }}
        >
          {t("当天结束")}
        </Button>
        {permanent && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              input.current!.value = ""
            }}
          >
            {t("长期有效")}
          </Button>
        )}
      </div>
    </div>
  )
}
