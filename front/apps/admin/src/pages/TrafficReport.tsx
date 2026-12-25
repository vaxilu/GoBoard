import {
  DateRangeField,
  DateRanges,
} from "@goboard/shared/components/date-range-field"
import { QueryView } from "@goboard/shared/components/query-view"
import { TrafficDaysChart } from "@goboard/shared/components/traffic-chart"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"

import {
  Comparisons,
  statsApi,
  TRAFFIC_KEPT_DAYS,
  type TrafficRank,
} from "../api/stats"
import { RankCard } from "./RankCard"
import type { ReportProps } from "./RevenueReport"

const DAY = 86_400_000

export function TrafficReport({ range, today, onRange }: ReportProps) {
  const key = DateRanges.format(range)
  const traffic = useQuery((signal) => statsApi.traffic(range, signal), key)
  useAutoRefresh(traffic, false, 60_000)
  const serverDay = today ?? DateTime.localDay()
  const { from, to } = DateRanges.bounds(range, serverDay)
  const kept = DateRanges.bounds({ days: TRAFFIC_KEPT_DAYS }, serverDay).from
  const count = (Date.parse(to) - Date.parse(from)) / DAY + 1
  const comparable = Date.parse(from) - count * DAY >= Date.parse(kept)
  const unfinished = to === serverDay

  function note({ compared, previous }: TrafficRank): string | undefined {
    if (previous === null) return undefined
    const amount = Traffic.format(previous)
    // 今天还没有结束，与昨天全天比较没有意义，只显示数值
    if (count === 1 && unfinished) {
      return t("昨日全天 {{amount}}", { amount })
    }
    const change = () => Comparisons.change({ current: compared, previous })
    if (unfinished) {
      const current = Traffic.format(compared)
      return previous === 0
        ? t("截至昨日 {{current}}，上期同期 {{amount}}", { current, amount })
        : t("截至昨日 {{current}}，上期同期 {{amount}}，{{change}}", {
            current,
            amount,
            change: change(),
          })
    }
    return previous === 0
      ? t("此前 {{count}} 天 {{amount}}", { count, amount })
      : t("此前 {{count}} 天 {{amount}}，{{change}}", {
          count,
          amount,
          change: change(),
        })
  }

  return (
    <section aria-labelledby="traffic" className="grid grid-cols-1 gap-4">
      <h2 id="traffic" className="text-lg font-semibold">
        {t("流量")}
      </h2>
      <DateRangeField
        label={t("时间范围")}
        presets={[1, 7, 30, 90, 180, 365]}
        value={range}
        today={today}
        onChange={onRange}
      />
      <QueryView query={traffic}>
        {(days) => (
          <TrafficDaysChart key={key} title={t("全站流量")} days={days} />
        )}
      </QueryView>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <RankCard
          title={t("节点流量排行")}
          description={t("实际流量")}
          empty={t("暂无流量")}
          load={(signal) => statsApi.servers(range, signal)}
          range={key}
          format={Traffic.format}
          item={(row) => ({
            id: row.id,
            name: row.name || t("已删除的节点 #{{id}}", { id: row.id }),
            value: row.value,
            note: note(row),
            to: row.name && `/servers?detail=${row.id}`,
          })}
        />
        <RankCard
          title={t("用户流量排行")}
          description={
            comparable || from < kept
              ? t("计入额度的流量")
              : t("计入额度的流量。最近 {{count}} 天内的范围可与上期比较", {
                  count: TRAFFIC_KEPT_DAYS / 2,
                })
          }
          unavailable={
            from < kept
              ? t("仅支持查询最近 {{count}} 天", { count: TRAFFIC_KEPT_DAYS })
              : undefined
          }
          empty={t("暂无流量")}
          load={(signal) => statsApi.users(range, signal)}
          range={key}
          format={Traffic.format}
          item={(row) => ({
            id: row.id,
            name: row.name,
            value: row.value,
            note: note(row),
            to: `/users/${row.id}`,
          })}
        />
      </div>
    </section>
  )
}
