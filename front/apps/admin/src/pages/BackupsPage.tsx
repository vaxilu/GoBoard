import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { DateTime } from "@goboard/shared/lib/date-time"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"
import { useState, type ComponentProps } from "react"

import {
  backupDetails,
  backupsApi,
  type Backup,
  type BackupUpload,
} from "../api/backups"
import { BackupResult } from "./BackupResult"

const REFRESH_MS = 3000

const uploads: Record<
  BackupUpload,
  { label: string; tone: ComponentProps<typeof Badge>["tone"] }
> = {
  none: { label: msg("未上传"), tone: "neutral" },
  running: { label: msg("上传中"), tone: "warning" },
  done: { label: msg("已上传"), tone: "good" },
  failed: { label: msg("上传失败"), tone: "danger" },
}

export function BackupsPage() {
  const query = useQuery((signal) => backupsApi.list(signal))
  const [deleting, setDeleting] = useState<Backup>()
  const { pending, run } = useAction()
  const running = query.data?.running_since != null
  useAutoRefresh(query, !running, REFRESH_MS)

  const start = () =>
    run(async () => {
      try {
        await backupsApi.start()
      } catch (error) {
        Toast.error(ApiError.messageOf(error))
      }
      query.reload()
    })

  return (
    <>
      <PageHeader title={t("数据库备份")}>
        <Button
          disabled={pending || running || !query.data?.available}
          onClick={() => void start()}
        >
          {running ? t("备份中…") : t("立即备份")}
        </Button>
      </PageHeader>
      <QueryView query={query}>
        {({ available, items }) => (
          <DataList
            label={t("数据库备份")}
            rows={items.map((backup, id) => ({ ...backup, id }))}
            rowKey={({ id }) => id}
            empty={
              running
                ? t("正在备份")
                : available
                  ? t("暂无备份")
                  : t(
                      "没有设置备份目录，请在服务器上设置环境变量 GOBOARD_BACKUP_DIR"
                    )
            }
            columns={[
              {
                header: t("时间"),
                cell: ({ started_at }) => <DateTimeText iso={started_at} />,
              },
              {
                header: t("大小"),
                cell: ({ size, failure }) =>
                  size === 0 || failure === "missing"
                    ? "—"
                    : Traffic.format(size),
              },
              {
                header: t("结果"),
                cell: (backup) => <BackupResult backup={backup} />,
              },
              {
                header: t("上传", { context: "backup" }),
                cell: ({ upload }) => (
                  <Badge tone={uploads[upload].tone}>
                    {t(uploads[upload].label)}
                  </Badge>
                ),
              },
              {
                header: t("错误"),
                long: true,
                cell: ({ detail }) =>
                  backupDetails.includes(detail) ? t(detail) : detail || "—",
              },
              {
                header: t("文件名"),
                long: true,
                cell: ({ name }) => (
                  <span className="font-mono text-sm">
                    <bdi>{name}</bdi>
                  </span>
                ),
              },
            ]}
            actions={(backup) => (
              <Button
                size="sm"
                variant="destructive"
                disabled={running}
                aria-label={t("删除 {{name}}", { name: backup.name })}
                onClick={() => setDeleting(backup)}
              >
                {t("删除")}
              </Button>
            )}
          />
        )}
      </QueryView>
      {deleting && (
        <ConfirmDialog
          title={t("删除这份备份？")}
          description={t(
            "{{time}} 的备份将从服务器删除，无法恢复。已上传的副本会保留。",
            {
              time: `${DateTime.formatDate(deleting.started_at)} ${DateTime.formatTime(deleting.started_at)}`,
            }
          )}
          confirmLabel={t("删除")}
          onClose={() => setDeleting(undefined)}
          onConfirm={async () => {
            await backupsApi.delete(deleting.name)
            setDeleting(undefined)
            query.reload()
          }}
        />
      )}
    </>
  )
}
