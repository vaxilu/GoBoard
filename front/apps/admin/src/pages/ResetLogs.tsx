import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"
import { Link } from "react-router"

import {
  resetSourceLabels,
  trafficResetsApi,
  type ResetLog,
  type ResetLogFilter,
} from "../api/traffic-resets"
import { useListParams } from "../use-list-params"

// 流量重置日志。指定 filter.user_id 时是该用户的历史，不显示用户列
export function ResetLogs({ filter }: { filter: ResetLogFilter }) {
  const { page, setPage } = useListParams()
  const logs = useQuery(
    (signal) => trafficResetsApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )
  const time = {
    header: t("重置时间"),
    cell: (log: ResetLog) => <DateTimeText iso={log.created_at} />,
  }

  return (
    <QueryView query={logs}>
      {({ items, total }) => (
        <>
          <DataList
            label={t("流量重置")}
            rows={items}
            rowKey={(log) => log.id}
            empty={t("暂无重置记录")}
            columns={[
              ...(filter.user_id === undefined
                ? ([
                    {
                      header: t("用户", { context: "item" }),
                      cell: (log: ResetLog) => (
                        <Link
                          to={`/users/${log.user_id}`}
                          className="-my-2.5 inline-block py-2.5 hover:underline compact:my-0 compact:py-0"
                        >
                          <bdi>{log.email}</bdi>
                        </Link>
                      ),
                    },
                    time,
                  ] as const)
                : ([time] as const)),
              {
                header: t("来源"),
                cell: ({ source }) => t(resetSourceLabels[source]),
              },
              {
                header: t("重置前用量"),
                cell: ({ upload, download }) =>
                  Traffic.format(upload + download),
              },
              { header: t("上传"), cell: (log) => Traffic.format(log.upload) },
              {
                header: t("下载"),
                cell: (log) => Traffic.format(log.download),
              },
              {
                header: t("操作人"),
                long: true,
                cell: (log) => <bdi>{log.operator_email || "—"}</bdi>,
              },
              {
                header: t("原因"),
                long: true,
                cell: (log) => <bdi>{log.note || "—"}</bdi>,
              },
            ]}
          />
          <Pagination
            page={page}
            total={total}
            onChange={setPage}
          />
        </>
      )}
    </QueryView>
  )
}
