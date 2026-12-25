import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { auditLogsApi } from "../api/audit"
import { useListParams } from "../use-list-params"

export function AuditLogsPage() {
  const { page, setPage } = useListParams()
  const logs = useQuery(
    (signal) => auditLogsApi.list(page, signal),
    String(page)
  )

  return (
    <>
      <PageHeader title={t("审计日志")} />
      <QueryView query={logs}>
        {({ items, total }) => (
          <>
            <DataList
              label={t("审计日志")}
              rows={items}
              rowKey={(log) => log.id}
              empty={t("暂无审计日志")}
              columns={[
                {
                  header: t("用户", { context: "item" }),
                  cell: (log) => log.email,
                },
                { header: t("规则"), long: true, cell: (log) => log.rule_name },
                {
                  header: t("节点", { context: "item" }),
                  long: true,
                  cell: (log) => log.server_name,
                },
                { header: t("次数"), cell: (log) => log.count },
                {
                  header: t("最近触发"),
                  cell: (log) => <DateTimeText iso={log.last_at} />,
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
    </>
  )
}
