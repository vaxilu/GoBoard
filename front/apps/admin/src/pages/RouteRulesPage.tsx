import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge, Tags } from "@goboard/shared/components/status-badge"
import { Tabs } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"
import { useSearchParams } from "react-router"

import {
  outboundsApi,
  routeRulesApi,
  type Outbound,
  type RouteRule,
} from "../api/routes"
import { serversApi } from "../api/servers"
import { OutboundModal, outboundTypes } from "./OutboundModal"
import { routeActions, RouteRuleModal } from "./RouteRuleModal"

type RouteDialog =
  | { kind: "create-rule" | "create-outbound" }
  | { kind: "edit-rule" | "delete-rule"; rule: RouteRule }
  | { kind: "edit-outbound" | "delete-outbound"; outbound: Outbound }

export function RouteRulesPage() {
  const query = useQuery(async (signal) => {
    const [rules, outbounds, servers] = await Promise.all([
      routeRulesApi.list(signal),
      outboundsApi.list(signal),
      serversApi.list(signal),
    ])
    // 子节点没有自己的 soga，不能单独设置规则
    const parents = servers.filter(({ parent_id }) => parent_id === null)
    return { rules, outbounds, servers: parents }
  })
  const [dialog, setDialog] = useState<RouteDialog>()
  const [params, setParams] = useSearchParams()
  const { outbounds = [], servers = [] } = query.data ?? {}

  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  function renderDialog(dialog: RouteDialog) {
    switch (dialog.kind) {
      case "create-rule":
      case "edit-rule":
        return (
          <RouteRuleModal
            rule={dialog.kind === "edit-rule" ? dialog.rule : undefined}
            servers={servers}
            outbounds={outbounds}
            onDone={done}
            onClose={close}
          />
        )
      case "delete-rule":
        return (
          <ConfirmDialog
            title={t("删除规则“{{name}}”？", { name: dialog.rule.name })}
            description={
              dialog.rule.action === "block"
                ? t("它的审计日志会一并删除，删除后无法恢复。")
                : t("删除后无法恢复。")
            }
            confirmLabel={t("删除")}
            onClose={close}
            onConfirm={async () => {
              await routeRulesApi.delete(dialog.rule.id)
              done()
            }}
          />
        )
      case "create-outbound":
      case "edit-outbound":
        return (
          <OutboundModal
            outbound={
              dialog.kind === "edit-outbound" ? dialog.outbound : undefined
            }
            onDone={() => {
              done()
              // 在规则列表里新建时，切换过去才能看到结果
              if (params.get("tab") !== "outbounds") {
                setParams({ tab: "outbounds" })
              }
            }}
            onClose={close}
          />
        )
      case "delete-outbound":
        return (
          <ConfirmDialog
            title={t("删除出站“{{name}}”？", { name: dialog.outbound.name })}
            description={t("删除后无法恢复。")}
            confirmLabel={t("删除")}
            onClose={close}
            onConfirm={async () => {
              await outboundsApi.delete(dialog.outbound.id)
              done()
            }}
          />
        )
      default:
        return dialog satisfies never
    }
  }

  const rulesTab = () => (
    <>
      <p className="mb-3 text-sm text-muted-foreground">
        {t(
          "直连优先于拦截；没有被拦截的访问按列表顺序匹配直连与代理规则，先匹配的生效。"
        )}
      </p>
      <QueryView query={query}>
        {({ rules, servers, outbounds }) => (
          <DataList
            label={t("路由规则")}
            rows={rules}
            rowKey={(rule) => rule.id}
            empty={t("暂无路由规则")}
            onReorder={async (ids) => {
              await routeRulesApi.sort(ids)
              query.reload()
            }}
            columns={[
              { header: t("名称"), cell: (rule) => <bdi>{rule.name}</bdi> },
              {
                header: t("动作"),
                cell: ({ action }) => {
                  const { tone, label } = routeActions[action]
                  return <Badge tone={tone}>{t(label)}</Badge>
                },
              },
              {
                header: t("匹配规则"),
                long: true,
                cell: ({ matches }) => <Matches matches={matches} />,
              },
              {
                header: t("去向"),
                long: true,
                cell: (rule) => <Target rule={rule} outbounds={outbounds} />,
              },
              {
                header: t("节点"),
                long: true,
                cell: (rule) =>
                  rule.all_servers ? (
                    t("全部节点")
                  ) : rule.server_ids.length === 0 ? (
                    <Badge tone="warning">{t("无节点")}</Badge>
                  ) : (
                    <Tags
                      tags={servers
                        .filter(({ id }) => rule.server_ids.includes(id))
                        .map(({ name }) => name)}
                    />
                  ),
              },
            ]}
            actions={(rule) => (
              <RowActions
                name={rule.name}
                onEdit={() => setDialog({ kind: "edit-rule", rule })}
                onDelete={() => setDialog({ kind: "delete-rule", rule })}
              />
            )}
          />
        )}
      </QueryView>
    </>
  )

  const outboundsTab = () => (
    <QueryView query={query}>
      {({ outbounds }) => (
        <DataList
          label={t("出站")}
          rows={outbounds}
          rowKey={(outbound) => outbound.id}
          empty={t("暂无出站")}
          columns={[
            {
              header: t("名称"),
              cell: (outbound) => <bdi>{outbound.name}</bdi>,
            },
            {
              header: t("类型"),
              cell: ({ type }) => t(outboundTypes[type].label),
            },
            {
              header: t("地址"),
              long: true,
              cell: ({ settings }) => `${settings.server}:${settings.port}`,
            },
            { header: t("规则数"), cell: ({ rule_count }) => rule_count },
          ]}
          actions={(outbound) => (
            <RowActions
              name={outbound.name}
              onEdit={() => setDialog({ kind: "edit-outbound", outbound })}
              onDelete={() => setDialog({ kind: "delete-outbound", outbound })}
            />
          )}
        />
      )}
    </QueryView>
  )

  return (
    <>
      <PageHeader title={t("路由规则")}>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            onClick={() => setDialog({ kind: "create-outbound" })}
          >
            {t("新建出站")}
          </Button>
          <Button
            disabled={!query.data}
            onClick={() => setDialog({ kind: "create-rule" })}
          >
            {t("新建规则")}
          </Button>
        </div>
      </PageHeader>
      <Tabs
        label={t("路由规则")}
        tabs={[
          { value: "rules", label: t("路由规则"), content: rulesTab },
          { value: "outbounds", label: t("出站"), content: outboundsTab },
        ]}
      />
      {dialog && renderDialog(dialog)}
    </>
  )
}

const SHOWN_MATCHES = 3

function Matches({ matches }: { matches: string[] }) {
  return (
    <span className="grid gap-1" title={matches.join("\n")}>
      {matches.slice(0, SHOWN_MATCHES).map((match, index) => (
        <code key={index} className="font-mono">
          {match}
        </code>
      ))}
      {matches.length > SHOWN_MATCHES && (
        <span className="text-muted-foreground">
          {t("共 {{count}} 条", { count: matches.length })}
        </span>
      )}
    </span>
  )
}

function Target({
  rule,
  outbounds,
}: {
  rule: RouteRule
  outbounds: Outbound[]
}) {
  switch (rule.action) {
    case "block":
    case "direct":
      return "—"
    case "dns":
      return <code className="font-mono">{rule.dns}</code>
    case "proxy":
      return (
        <bdi>{outbounds.find(({ id }) => id === rule.outbound_id)?.name}</bdi>
      )
    default:
      return rule.action satisfies never
  }
}

function RowActions({
  name,
  onEdit,
  onDelete,
}: {
  name: string
  onEdit: () => void
  onDelete: () => void
}) {
  return (
    <>
      <Button
        size="sm"
        variant="outline"
        aria-label={t("编辑 {{name}}", { name })}
        onClick={onEdit}
      >
        {t("编辑")}
      </Button>
      <Button
        size="sm"
        variant="destructive"
        aria-label={t("删除 {{name}}", { name })}
        onClick={onDelete}
      >
        {t("删除")}
      </Button>
    </>
  )
}
