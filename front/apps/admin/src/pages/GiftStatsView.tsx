import {
  DateRangeField,
  DateRanges,
} from "@goboard/shared/components/date-range-field"
import { QueryView } from "@goboard/shared/components/query-view"
import { SeriesChart } from "@goboard/shared/components/series-chart"
import { StatCard } from "@goboard/shared/components/stat-card"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"

import { giftUsagesApi } from "../api/gift-cards"
import { useListParams } from "../use-list-params"

export function GiftStatsView() {
  const { params, setFilter } = useListParams()
  const range = DateRanges.parse(params.get("range"), { days: 30 })
  const stats = useQuery(
    (signal) => giftUsagesApi.stats(range, signal),
    DateRanges.format(range)
  )

  return (
    <div className="grid gap-4">
      <DateRangeField
        label={t("时间范围")}
        presets={[7, 30, 90, 180, 365]}
        value={range}
        today={stats.data?.today}
        onChange={(range) =>
          setFilter("range", DateRanges.format(range), { replace: true })
        }
      />
      <QueryView query={stats}>
        {({
          templates,
          enabled_templates,
          codes,
          used_codes,
          usages,
          daily,
        }) => (
          <div className="grid gap-4">
            <ul className="grid gap-4 sm:grid-cols-3">
              <StatCard
                label={t("启用的模板")}
                value={I18n.number(enabled_templates)}
                total={I18n.number(templates)}
              />
              <StatCard
                label={t("已使用的兑换码")}
                value={I18n.number(used_codes)}
                total={I18n.number(codes)}
              />
              <StatCard label={t("累计兑换次数")} value={I18n.number(usages)} />
            </ul>
            <SeriesChart
              title={t("每日兑换次数")}
              label={t("按日期查看兑换次数")}
              empty={t("暂无兑换记录")}
              kind="bar"
              points={daily.map(({ date }) => ({
                label: DateTime.formatDay(date),
                tick: DateTime.formatMonthDay(date),
              }))}
              series={[
                {
                  name: t("兑换次数"),
                  values: daily.map(({ count }) => count),
                },
              ]}
            />
          </div>
        )}
      </QueryView>
    </div>
  )
}
