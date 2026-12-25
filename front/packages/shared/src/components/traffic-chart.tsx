import { DateTime } from "../lib/date-time"
import { t } from "../lib/i18n"
import { TrafficSeries, type TrafficDay } from "../lib/traffic-series"
import { Traffic } from "../lib/units"
import { SeriesChart } from "./series-chart"

const DAYS = 30

// 最近 30 天的流量，items 中没有的日期补零
export function TrafficChart({ items }: { items: TrafficDay[] }) {
  return (
    <TrafficDaysChart
      title={t("近 {{count}} 天流量", { count: DAYS })}
      days={TrafficSeries.fill(items, DAYS)}
    />
  )
}

// days 为连续的日期
export function TrafficDaysChart({
  title,
  days,
}: {
  title: string
  days: TrafficDay[]
}) {
  const metered = days.some((day) => day.charged !== undefined)
  const total = days.reduce((sum, day) => sum + day.upload + day.download, 0)

  return (
    <SeriesChart
      kind="bar"
      title={title}
      summary={t("合计 {{amount}}", { amount: Traffic.format(total) })}
      label={t("按日期查看流量")}
      empty={t("暂无流量")}
      format={Traffic.format}
      axis={Traffic.axis}
      points={days.map(({ date }) => ({
        label: DateTime.formatDay(date),
        tick: DateTime.formatMonthDay(date),
      }))}
      series={[
        { name: t("下载"), values: days.map((day) => day.download) },
        { name: t("上传"), values: days.map((day) => day.upload) },
        ...(metered
          ? [
              {
                name: t("计入额度"),
                values: days.map((day) => day.charged ?? 0),
                readingOnly: true,
              },
            ]
          : []),
      ]}
    />
  )
}
