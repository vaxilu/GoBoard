import { cn } from "cn"

import { t } from "../lib/i18n"
import { Traffic } from "../lib/units"

export function TrafficMeter({
  used,
  limit,
  className,
}: {
  used: number
  limit: number
  className?: string
}) {
  const percent = limit > 0 ? Math.min(100, (used / limit) * 100) : 0
  const text = `${Traffic.format(used)} / ${Traffic.format(limit)}`

  return (
    <div className={cn("grid min-w-0 gap-1.5", className)}>
      <span className="tabular-nums">{text}</span>
      <div
        role="meter"
        aria-label={t("已用流量")}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(percent)}
        aria-valuetext={text}
        className="h-2 overflow-hidden rounded-full bg-foreground/10"
      >
        <div
          className={cn(
            "h-full rounded-full",
            percent >= 100
              ? "bg-red-600 dark:bg-red-500"
              : percent >= 80
                ? "bg-amber-600 dark:bg-amber-500"
                : "bg-chart-1"
          )}
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  )
}
