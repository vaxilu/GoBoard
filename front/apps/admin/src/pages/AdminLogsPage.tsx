import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { DateField, SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { X } from "lucide-react"
import { useState } from "react"

import { adminLogsApi, type AdminLog } from "../api/admin-logs"
import { useListParams } from "../use-list-params"

export function AdminLogsPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    method: params.get("method") ?? "",
    admin_id: params.get("admin_id") ?? "",
    from: params.get("from") ?? "",
    to: params.get("to") ?? "",
  }
  const logs = useQuery(
    async (signal) => adminLogsApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )
  const [selected, setSelected] = useState<AdminLog>()

  return (
    <>
      <PageHeader title={t("操作日志")} />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_10rem_11rem_11rem]"
        count={[filter.method, filter.from, filter.to].filter(Boolean).length}
        search={
          <SearchForm
            label={t("路径或内容")}
            value={filter.q}
            onSearch={(text) => setFilter("q", text)}
          />
        }
      >
        <SelectField
          label={t("请求方法")}
          fieldClassName="max-lg:col-span-2"
          value={filter.method}
          onChange={(event) => setFilter("method", event.target.value)}
        >
          <option value="">{t("全部")}</option>
          {["POST", "PUT", "DELETE"].map((method) => (
            <option key={method}>{method}</option>
          ))}
        </SelectField>
        <DateField
          label={t("开始日期")}
          value={filter.from}
          max={filter.to}
          onChange={(day) => setFilter("from", day, { replace: true })}
        />
        <DateField
          label={t("结束日期")}
          value={filter.to}
          min={filter.from || undefined}
          onChange={(day) => setFilter("to", day, { replace: true })}
        />
      </ListFilters>
      <QueryView query={logs}>
        {({ items, total }) => (
          <>
            {filter.admin_id && (
              <Button
                variant="outline"
                className="mb-4 h-auto max-w-full py-2 text-start wrap-anywhere whitespace-normal"
                onClick={() => setFilter("admin_id", "")}
              >
                {t("管理员：{{name}}", {
                  name: items[0]?.admin_email ?? filter.admin_id,
                })}
                <X aria-label={t("清除")} />
              </Button>
            )}
            <DataList
              label={t("操作日志")}
              rows={items}
              rowKey={(log) => log.id}
              empty={t("没有符合条件的操作日志")}
              columns={[
                {
                  header: t("请求"),
                  cell: (log) => <Request log={log} />,
                },
                {
                  header: t("管理员"),
                  long: true,
                  cell: (log) => log.admin_email,
                },
                { header: t("IP"), long: true, cell: (log) => log.ip },
                {
                  header: t("状态码"),
                  cell: (log) => <StatusCode status={log.status} />,
                },
                {
                  header: t("时间"),
                  cell: (log) => <DateTimeText iso={log.created_at} />,
                },
              ]}
              actions={(log) => (
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("查看 {{name}} 的详情", {
                    name: `${log.method} ${log.path.replace("/api/v1/admin", "")}`,
                  })}
                  onClick={() => setSelected(log)}
                >
                  {t("详情")}
                </Button>
              )}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {selected && (
        <LogDetailModal
          log={selected}
          onFilter={() => {
            setFilter("admin_id", String(selected.admin_id))
            setSelected(undefined)
          }}
          onClose={() => setSelected(undefined)}
        />
      )}
    </>
  )
}

function Request({ log }: { log: AdminLog }) {
  return (
    <span className="font-mono text-sm wrap-anywhere">
      <Badge tone="neutral">{log.method}</Badge>{" "}
      {log.path.replace("/api/v1/admin", "")}
    </span>
  )
}

function StatusCode({ status }: { status: number }) {
  return <Badge tone={status < 400 ? "good" : "danger"}>{status}</Badge>
}

// 截断的内容不是完整的 JSON，按原文显示
function formatBody(body: string): string {
  try {
    return JSON.stringify(JSON.parse(body), null, 2)
  } catch {
    return body
  }
}

function LogDetailModal({
  log,
  onFilter,
  onClose,
}: {
  log: AdminLog
  onFilter: () => void
  onClose: () => void
}) {
  return (
    <Modal title={t("操作详情")} className="max-w-2xl" onClose={onClose}>
      <ModalBody className="grid content-start gap-4">
        <Details
          items={[
            [t("请求"), <Request log={log} />],
            [t("管理员"), <bdi>{log.admin_email}</bdi>],
            [t("IP"), log.ip],
            [t("状态码"), <StatusCode status={log.status} />],
            [t("时间"), <DateTimeText iso={log.created_at} />],
          ]}
        />
        <section className="grid min-w-0 gap-2">
          <h3 className="text-sm font-medium">{t("请求内容")}</h3>
          <pre
            dir="ltr"
            className="rounded-lg bg-muted p-3 font-mono text-sm wrap-anywhere whitespace-pre-wrap"
          >
            {log.request_body ? formatBody(log.request_body) : t("没有记录")}
          </pre>
        </section>
        <Button
          variant="outline"
          className="justify-self-start max-sm:w-full"
          onClick={onFilter}
        >
          {t("只看该管理员的操作")}
        </Button>
      </ModalBody>
    </Modal>
  )
}
