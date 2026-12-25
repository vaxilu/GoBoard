import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { msg, t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { jobsApi, type Job, type JobStatus } from "../api/jobs"
import { systemApi } from "../api/system"
import { useListParams } from "../use-list-params"
import { SystemStatusView } from "./SystemStatusView"

const jobStatuses: Record<JobStatus, string> = {
  failed: msg("失败"),
  pending: msg("等待中"),
  running: msg("执行中"),
  done: msg("已完成"),
}

export function SystemPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const param = params.get("status") ?? ""
  const status: JobStatus =
    param in jobStatuses ? (param as JobStatus) : "failed"
  const system = useQuery((signal) => systemApi.status(signal))
  const jobs = useQuery(
    (signal) => jobsApi.list(page, status, signal),
    JSON.stringify([page, status])
  )
  const reload = () => {
    system.reload()
    jobs.reload()
  }

  return (
    <>
      <PageHeader title={t("系统状态")}>
        <Button
          variant="outline"
          disabled={system.pending || jobs.pending}
          onClick={reload}
        >
          {t("刷新")}
        </Button>
      </PageHeader>
      <div className="grid gap-6">
        <QueryView query={system}>
          {(status) => <SystemStatusView status={status} />}
        </QueryView>
        <section>
          <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
            <h2 className="font-medium">{t("队列任务")}</h2>
            <SelectField
              label={t("状态")}
              fieldClassName="w-40"
              value={status}
              onChange={(event) => setFilter("status", event.target.value)}
            >
              {Object.entries(jobStatuses).map(([value, label]) => (
                <option key={value} value={value}>
                  {t(label)}
                </option>
              ))}
            </SelectField>
          </div>
          <QueryView query={jobs}>
            {({ items, total }) => (
              <>
                <JobList jobs={items} onChange={reload} />
                <Pagination
                  page={page}
                  total={total}
                  onChange={setPage}
                />
              </>
            )}
          </QueryView>
        </section>
      </div>
    </>
  )
}

function JobList({ jobs, onChange }: { jobs: Job[]; onChange: () => void }) {
  const [deleting, setDeleting] = useState<Job>()
  const { pending, run } = useAction()

  function retry(job: Job) {
    void run(async () => {
      try {
        await jobsApi.retry(job.id)
        Toast.success(t("已重新加入队列"))
      } catch (error) {
        Toast.error(ApiError.messageOf(error))
      }
      onChange()
    })
  }

  return (
    <>
      <DataList
        label={t("队列任务")}
        rows={jobs}
        rowKey={(job) => job.id}
        empty={t("暂无任务")}
        columns={[
          {
            header: t("任务"),
            cell: (job) => (
              <span className="font-mono text-sm">
                #{job.id} {job.kind}
              </span>
            ),
          },
          { header: t("执行次数"), cell: (job) => job.attempts },
          {
            header: t("错误"),
            long: true,
            cell: (job) => job.last_error || "—",
          },
          {
            header: t("加入时间"),
            cell: (job) => <DateTimeText iso={job.created_at} />,
          },
          {
            header: t("计划执行"),
            cell: (job) => <DateTimeText iso={job.run_at} />,
          },
          {
            header: t("结束时间"),
            cell: (job) =>
              job.finished_at === null ? (
                "—"
              ) : (
                <DateTimeText iso={job.finished_at} />
              ),
          },
        ]}
        actions={(job) => (
          <>
            {job.status === "failed" && (
              <Button
                size="sm"
                variant="outline"
                disabled={pending}
                aria-label={t("重试 {{name}}", { name: `#${job.id}` })}
                onClick={() => retry(job)}
              >
                {t("重试")}
              </Button>
            )}
            {job.status !== "running" && (
              <Button
                size="sm"
                variant="destructive"
                aria-label={t("删除 {{name}}", { name: `#${job.id}` })}
                onClick={() => setDeleting(job)}
              >
                {t("删除")}
              </Button>
            )}
          </>
        )}
      />
      {deleting && (
        <ConfirmDialog
          title={t("删除任务 {{name}}？", { name: `#${deleting.id}` })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={() => setDeleting(undefined)}
          onConfirm={async () => {
            await jobsApi.delete(deleting.id)
            setDeleting(undefined)
            onChange()
          }}
        />
      )}
    </>
  )
}
