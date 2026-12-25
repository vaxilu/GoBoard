import { DataList } from "@goboard/shared/components/data-list"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useListParams } from "@goboard/shared/hooks/use-list-params"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { t } from "@goboard/shared/lib/i18n"
import { Rate, Traffic } from "@goboard/shared/lib/units"

import { trafficApi, type UserTrafficDay } from "../api/traffic"

export function TrafficPage() {
  const traffic = useQuery((signal) => trafficApi.all(signal))

  return (
    <>
      <PageHeader title={t("流量明细")} />
      <p className="mb-4 text-sm text-muted-foreground">
        {t("最近 {{count}} 天每天的用量，按倍率分开显示。", { count: 90 })}
      </p>
      <QueryView query={traffic}>
        {(days) => <Records days={days} />}
      </QueryView>
    </>
  )
}

function Records({ days }: { days: UserTrafficDay[] }) {
  const { page, setPage } = useListParams()
  const rows = days
    .toReversed()
    .flatMap(({ date, rates }) => rates.map((rate) => ({ date, ...rate })))
    .map((row, id) => ({ id, ...row }))

  return (
    <>
      <DataList
        label={t("流量明细")}
        rows={page.slice(rows)}
        rowKey={({ id }) => id}
        empty={t("暂无流量")}
        columns={[
          { header: t("日期"), cell: ({ date }) => DateTime.formatDay(date) },
          {
            header: t("上传"),
            cell: ({ upload }) => Traffic.format(upload),
          },
          {
            header: t("下载"),
            cell: ({ download }) => Traffic.format(download),
          },
          {
            header: t("倍率"),
            cell: ({ rate_percent }) => Rate.format(rate_percent),
          },
          {
            header: t("计入额度"),
            cell: ({ charged }) => Traffic.format(charged),
          },
        ]}
      />
      <Pagination
        page={page}
        total={rows.length}
        onChange={setPage}
      />
    </>
  )
}
