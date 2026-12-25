import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { Badge } from "@goboard/shared/components/status-badge"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Rate, Traffic } from "@goboard/shared/lib/units"

import type { ServerLoad, ServerState, ServerSummary } from "../api/servers"

export const serverStates: Record<
  ServerState,
  { tone: "good" | "warning" | "neutral"; label: string }
> = {
  normal: { tone: "good", label: msg("正常") },
  idle: { tone: "warning", label: msg("在线，无上报") },
  offline: { tone: "neutral", label: msg("离线") },
}

export function ServerStateBadge({ state }: { state: ServerState }) {
  const { tone, label } = serverStates[state]
  return <Badge tone={tone}>{t(label)}</Badge>
}

export function ServerTraffic({ server }: { server: ServerSummary }) {
  if (server.parent_id !== null) return "—"
  const used = server.upload + server.download
  return server.traffic_limit === null ? (
    Traffic.format(used)
  ) : (
    <TrafficMeter
      className="min-w-28"
      used={used}
      limit={server.traffic_limit}
    />
  )
}

// 时段倍率生效时同时显示基础倍率
export function ServerRate({ server }: { server: ServerSummary }) {
  const { rate_percent, current_rate_percent } = server
  if (rate_percent === current_rate_percent) return Rate.format(rate_percent)
  return (
    <span className="inline-grid">
      {Rate.format(current_rate_percent)}
      <span className="text-xs text-muted-foreground">
        {t("基础 {{rate}}", { rate: Rate.format(rate_percent) })}
      </span>
    </span>
  )
}

export function Load({ status }: { status: ServerLoad }) {
  const memory = status.mem_total > 0 ? status.mem_used / status.mem_total : 0
  return (
    <>
      <span className="whitespace-nowrap">
        CPU {I18n.percent(status.cpu / 100)} ·
      </span>{" "}
      <span className="whitespace-nowrap">
        {t("内存")} {I18n.percent(memory)}
      </span>
    </>
  )
}

export function loadItems(status: ServerLoad): [string, string][] {
  const usage = (used: number, total: number) =>
    `${Traffic.format(used)} / ${Traffic.format(total)}`
  return [
    ["CPU", I18n.percent(status.cpu / 100, 1)],
    [t("内存"), usage(status.mem_used, status.mem_total)],
    [t("交换区"), usage(status.swap_used, status.swap_total)],
    [t("磁盘"), usage(status.disk_used, status.disk_total)],
    [t("运行时间"), DateTime.uptime(status.uptime)],
  ]
}
