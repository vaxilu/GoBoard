import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText } from "@goboard/shared/components/page"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { useEffect, useState, type ComponentProps } from "react"

import { mailApi, type Broadcast, type BroadcastStatus } from "../api/mail"

const REFRESH_MS = 10_000

const statuses: Record<
  BroadcastStatus,
  {
    label: string
    tone: ComponentProps<typeof Badge>["tone"]
    active: boolean
  }
> = {
  sending: { label: msg("发送中"), tone: "good", active: true },
  paused: { label: msg("已暂停，稍后继续"), tone: "warning", active: true },
  stopped: { label: msg("已停止"), tone: "neutral", active: false },
  done: { label: msg("已完成"), tone: "neutral", active: false },
}

// 进行中和刚结束的群发，没有时不显示
export function Broadcasts() {
  const { data = [], reload } = useQuery((signal) => mailApi.broadcasts(signal))
  const [stopping, setStopping] = useState<Broadcast>()
  const active = data.some(({ status }) => statuses[status].active)

  useEffect(() => {
    if (!active) return
    const timer = setInterval(reload, REFRESH_MS)
    return () => clearInterval(timer)
  }, [active, reload])

  if (data.length === 0) return null
  return (
    <section className="mb-6">
      <h2 className="mb-3 font-medium">{t("群发")}</h2>
      <DataList
        label={t("群发")}
        rows={data}
        rowKey={({ id }) => id}
        empty=""
        columns={[
          {
            header: t("主题"),
            cell: ({ subject }) => <bdi>{subject}</bdi>,
          },
          {
            header: t("状态"),
            cell: ({ status }) => (
              <Badge tone={statuses[status].tone}>
                {t(statuses[status].label)}
              </Badge>
            ),
          },
          {
            header: t("进度"),
            cell: ({ processed, total }) =>
              I18n.isolate(`${I18n.number(processed)} / ${I18n.number(total)}`),
          },
          {
            header: t("开始时间"),
            cell: ({ created_at }) => <DateTimeText iso={created_at} />,
          },
        ]}
        actions={
          active
            ? (broadcast) =>
                statuses[broadcast.status].active && (
                  <Button
                    size="sm"
                    variant="destructive"
                    aria-label={t("停止 {{name}}", { name: broadcast.subject })}
                    onClick={() => setStopping(broadcast)}
                  >
                    {t("停止")}
                  </Button>
                )
            : undefined
        }
      />
      {stopping && (
        <ConfirmDialog
          title={t("停止群发 {{name}}？", { name: stopping.subject })}
          description={t("还没有发出的邮件不再发送，停止后不能继续。")}
          confirmLabel={t("停止")}
          onClose={() => setStopping(undefined)}
          onConfirm={async () => {
            await mailApi.stopBroadcast(stopping.id)
            setStopping(undefined)
            reload()
          }}
        />
      )}
    </section>
  )
}
