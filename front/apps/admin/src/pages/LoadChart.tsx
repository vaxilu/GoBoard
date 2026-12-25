import { SelectField } from "@goboard/shared/components/fields"
import { QueryView } from "@goboard/shared/components/query-view"
import { SeriesChart } from "@goboard/shared/components/series-chart"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import type { LoadPoint } from "../api/servers"

const ranges = [1, 6, 24]

export function LoadChart({
  load,
}: {
  load: (hours: number, signal: AbortSignal) => Promise<LoadPoint[]>
}) {
  const [hours, setHours] = useState(1)
  const points = useQuery((signal) => load(hours, signal), String(hours))

  return (
    <section className="grid min-w-0 gap-3">
      <SelectField
        label={t("时间范围")}
        fieldClassName="sm:max-w-56"
        value={hours}
        onChange={(event) => setHours(Number(event.target.value))}
      >
        {ranges.map((count) => (
          <option key={count} value={count}>
            {t("最近 {{count}} 小时", { count })}
          </option>
        ))}
      </SelectField>
      <QueryView query={points}>
        {(items) => (
          <SeriesChart
            title={t("负载")}
            label={t("按时间查看负载")}
            empty={t("暂无负载记录")}
            kind="line"
            points={items.map(({ at }) => ({
              label: `${DateTime.formatDate(at)} ${DateTime.formatTime(at)}`,
              tick: DateTime.formatTime(at),
            }))}
            series={[
              { name: "CPU", values: items.map(({ cpu }) => cpu) },
              { name: t("内存"), values: items.map(({ mem }) => mem) },
              { name: t("交换区"), values: items.map(({ swap }) => swap) },
              { name: t("磁盘"), values: items.map(({ disk }) => disk) },
            ]}
            format={(value) => I18n.percent(value / 100)}
            axis={() => [0, 25, 50, 75, 100]}
          />
        )}
      </QueryView>
    </section>
  )
}
