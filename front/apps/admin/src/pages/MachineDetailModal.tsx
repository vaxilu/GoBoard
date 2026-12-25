import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import type { ReactNode } from "react"

import {
  machinesApi,
  type MachineDetail,
  type MachineServer,
} from "../api/machines"
import { settingsApi } from "../api/settings"
import { LoadChart } from "./LoadChart"
import { loadItems, ServerStateBadge } from "./server-parts"
import { SogaIntegration } from "./SogaIntegration"

// soga 的 nodes 参数，形如 vmess:1,2;ss:3，只包含启用的节点
function nodesParam(servers: MachineServer[]): string {
  const groups = new Map<string, number[]>()
  for (const { protocol, node_id, enabled } of servers) {
    if (!enabled) continue
    const type = protocol === "shadowsocks" ? "ss" : protocol
    groups.set(type, [...(groups.get(type) ?? []), node_id])
  }
  return Array.from(groups, ([type, ids]) => `${type}:${ids.join(",")}`).join(
    ";"
  )
}

export function MachineDetailModal({
  id,
  onClose,
}: {
  id: number
  onClose: () => void
}) {
  const query = useQuery(async (signal) => {
    const [machine, settings] = await Promise.all([
      machinesApi.get(id, signal),
      settingsApi.get(signal),
    ])
    return { machine, siteUrl: settings.site.site_url }
  })

  return (
    <Modal title={t("机器详情")} className="max-w-4xl" onClose={onClose}>
      <ModalBody>
        <QueryView query={query}>
          {({ machine, siteUrl }) => {
            const nodes = nodesParam(machine.servers)
            return (
              <div className="grid gap-6 md:grid-cols-2">
                <Status machine={machine} />
                {nodes === "" ? (
                  <section className="grid min-w-0 content-start gap-3">
                    <h2 className="font-medium">{t("soga 对接配置")}</h2>
                    <p className="text-sm text-muted-foreground">
                      {t("请先编辑机器，选择至少一个启用的节点。")}
                    </p>
                  </section>
                ) : (
                  <div className="grid min-w-0 content-start gap-3">
                    <SogaIntegration
                      siteUrl={siteUrl}
                      apiKey={machine.token}
                      configPath="machines"
                      configToken={machine.config_token}
                      target={[{ key: "nodes", value: nodes }]}
                      usesTls={machine.servers.some(
                        ({ enabled, needs_cert }) => enabled && needs_cert
                      )}
                      resetKeyDescription={t(
                        "旧密钥立即失效，需要在机器上重新运行命令后才能恢复对接。"
                      )}
                      onResetKey={async () => {
                        await machinesApi.resetToken(id)
                        query.reload()
                      }}
                      onResetConfigToken={async () => {
                        await machinesApi.resetConfigToken(id)
                        query.reload()
                      }}
                    />
                    <p className="text-sm text-muted-foreground">
                      {t(
                        "需要 soga 3.0 或更高版本。增减节点后，请重新运行安装命令。"
                      )}
                    </p>
                  </div>
                )}
                <div className="min-w-0 md:col-span-2">
                  <LoadChart
                    load={(hours, signal) =>
                      machinesApi.loads(id, hours, signal)
                    }
                  />
                </div>
              </div>
            )
          }}
        </QueryView>
      </ModalBody>
    </Modal>
  )
}

function Status({ machine }: { machine: MachineDetail }) {
  const items: [string, ReactNode][] = [
    [
      t("最近在线"),
      machine.last_seen_at === null ? (
        t("从未对接")
      ) : (
        <DateTimeText iso={machine.last_seen_at} />
      ),
    ],
  ]
  if (machine.status) items.push(...loadItems(machine.status))

  return (
    <section className="grid min-w-0 content-start gap-3">
      <h2 className="font-medium wrap-anywhere">{machine.name}</h2>
      {machine.notes !== "" && (
        <p className="text-sm wrap-anywhere whitespace-pre-line text-muted-foreground">
          {machine.notes}
        </p>
      )}
      <Details items={items} />
      {machine.skipped_rules.length > 0 && (
        <p role="alert" className="text-sm wrap-anywhere text-destructive">
          {t("以下路由规则只作用于部分节点，无法在这台机器上生效：{{names}}", {
            names: machine.skipped_rules.join(", "),
          })}
        </p>
      )}
      <h2 className="mt-3 font-medium">{t("节点")}</h2>
      {machine.servers.length === 0 && (
        <p className="text-sm text-muted-foreground">{t("暂无节点")}</p>
      )}
      <ul className="divide-y text-sm">
        {machine.servers.map((server) => (
          <li
            key={server.id}
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 py-2"
          >
            <span className="min-w-0 wrap-anywhere">
              <bdi>{server.name}</bdi>{" "}
              <span className="text-muted-foreground">
                {protocolNames[server.protocol]} · {server.node_id}
              </span>
            </span>
            {server.enabled ? (
              <ServerStateBadge state={server.state} />
            ) : (
              <Badge tone="neutral">{t("已停用")}</Badge>
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}
