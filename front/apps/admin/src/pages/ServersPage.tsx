import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { SelectField, SwitchField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Tags } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Selections, type Selection } from "@goboard/shared/lib/list-state"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { useState } from "react"

import { groupsApi } from "../api/groups"
import { machinesApi } from "../api/machines"
import {
  serversApi,
  type ServerPatch,
  type ServerSummary,
} from "../api/servers"
import { ServerList } from "../server-list"
import { useListParams } from "../use-list-params"
import { MachineDetailModal } from "./MachineDetailModal"
import { ServerBatchModal } from "./ServerBatchModal"
import { ServerDetailModal } from "./ServerDetailModal"
import { ServerFormModal } from "./ServerFormModal"
import {
  Load,
  ServerRate,
  serverStates,
  ServerStateBadge,
  ServerTraffic,
} from "./server-parts"

type ServerDialog =
  | { kind: "create" }
  | { kind: "detail" | "edit" | "machine"; id: number }
  | { kind: "batch"; ids: number[] }
  // name 为单个节点的名称，批量操作时没有
  | { kind: "delete" | "reset-traffic"; ids: number[]; name?: string }

export function ServersPage() {
  const query = useQuery(async (signal) => {
    const [servers, groups, machines] = await Promise.all([
      serversApi.list(signal),
      groupsApi.list(signal),
      machinesApi.list(signal),
    ])
    return { servers, groups, machines }
  })
  const { params, sort, setFilter, setSort } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    protocol: params.get("protocol") ?? "",
    groupId: params.get("group") ?? "",
    tag: params.get("tag") ?? "",
    state: params.get("state") ?? "",
  }
  // 从其他页面的链接打开详情
  const linked = params.get("detail")
  const [dialog, setDialog] = useState<ServerDialog | undefined>(
    linked ? { kind: "detail", id: Number(linked) } : undefined
  )
  const [selection, setSelection] = useState<Selection>(Selections.none)

  const all = query.data?.servers ?? []
  const groups = query.data?.groups ?? []
  const tags = ServerList.tags(all)
  const names = new Map(all.map(({ id, name }) => [id, name]))
  const groupNames = (server: ServerSummary) =>
    groups
      .filter(({ id }) => server.group_ids.includes(id))
      .map(({ name }) => name)
  const rows = ServerList.view(all, filter, sort)
  const complete = !sort && rows.length === all.length
  // 被筛选条件排除的节点不参与批量操作
  const selected = rows
    .map(({ id }) => id)
    .filter((id) => selection.ids.has(id))

  useAutoRefresh(query, dialog !== undefined || selected.length > 0)

  const close = () => {
    setDialog(undefined)
    if (linked) setFilter("detail", "", { replace: true })
  }
  const done = () => {
    close()
    query.reload()
  }
  const doneBatch = () => {
    setSelection(Selections.none)
    done()
  }

  async function perform(action: () => Promise<void>) {
    try {
      await action()
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
    query.reload()
  }

  const toggle = (server: ServerSummary, patch: ServerPatch) =>
    void perform(() => serversApi.batchUpdate([server.id], patch))

  function renderDialog(dialog: ServerDialog) {
    switch (dialog.kind) {
      case "create":
      case "edit":
        return (
          <ServerFormModal
            id={dialog.kind === "edit" ? dialog.id : undefined}
            groups={groups}
            machines={query.data?.machines ?? []}
            servers={all}
            onGroupCreated={query.reload}
            onClose={close}
            onDone={(createdId) => {
              done()
              // 新建后直接显示对接配置
              if (createdId !== undefined) {
                setDialog({ kind: "detail", id: createdId })
              }
            }}
          />
        )
      case "detail":
        return (
          <ServerDetailModal
            id={dialog.id}
            names={names}
            machines={query.data?.machines ?? []}
            onOpenMachine={(id) => setDialog({ kind: "machine", id })}
            onClose={close}
          />
        )
      case "machine":
        return <MachineDetailModal id={dialog.id} onClose={close} />
      case "batch":
        return (
          <ServerBatchModal
            ids={dialog.ids}
            groups={groups}
            onClose={close}
            onDone={doneBatch}
          />
        )
      case "delete":
        return (
          <ConfirmDialog
            title={
              dialog.name === undefined
                ? t("删除 {{count}} 个节点？", { count: dialog.ids.length })
                : t("删除节点“{{name}}”？", { name: dialog.name })
            }
            description={t("节点将立即断开对接，删除后无法恢复。")}
            confirmLabel={t("删除")}
            onClose={close}
            onConfirm={async () => {
              await serversApi.batchDelete(dialog.ids)
              doneBatch()
            }}
          />
        )
      case "reset-traffic":
        return (
          <ConfirmDialog
            title={
              dialog.name === undefined
                ? t("重置 {{count}} 个节点的流量？", {
                    count: dialog.ids.length,
                  })
                : t("重置节点“{{name}}”的流量？", { name: dialog.name })
            }
            description={t("节点的累计流量将清零，用户的已用流量不变。")}
            confirmLabel={t("重置")}
            onClose={close}
            onConfirm={async () => {
              await serversApi.resetTraffic(dialog.ids)
              doneBatch()
            }}
          />
        )
      default:
        return dialog satisfies never
    }
  }

  return (
    <>
      <PageHeader title={t("节点")}>
        <Button
          disabled={!query.data}
          onClick={() => setDialog({ kind: "create" })}
        >
          {t("新建节点")}
        </Button>
      </PageHeader>
      <ListFilters
        className="md:grid-cols-4 lg:grid-cols-[minmax(0,20rem)_repeat(4,minmax(0,11rem))]"
        count={
          [filter.state, filter.protocol, filter.groupId, filter.tag].filter(
            Boolean
          ).length
        }
        search={
          <SearchForm
            label={t("名称、地址或节点 ID")}
            value={filter.q}
            onSearch={(text) => setFilter("q", text)}
          />
        }
      >
        <FilterSelect
          label={t("状态")}
          value={filter.state}
          options={Object.entries(serverStates).map(([value, { label }]) => [
            value,
            t(label),
          ])}
          onChange={(value) => setFilter("state", value)}
        />
        <FilterSelect
          label={t("协议")}
          value={filter.protocol}
          options={Object.entries(protocolNames)}
          onChange={(value) => setFilter("protocol", value)}
        />
        <FilterSelect
          label={t("权限组")}
          value={filter.groupId}
          options={groups.map(({ id, name }) => [String(id), name])}
          onChange={(value) => setFilter("group", value)}
        />
        <FilterSelect
          label={t("标签")}
          value={filter.tag}
          options={tags.map((tag) => [tag, tag])}
          onChange={(value) => setFilter("tag", value)}
        />
      </ListFilters>
      <QueryView query={query}>
        {() => (
          <DataList
            name="servers"
            label={t("节点")}
            rows={rows}
            rowKey={(server) => server.id}
            empty={all.length === 0 ? t("暂无节点") : t("没有符合条件的节点")}
            sort={sort}
            onSort={setSort}
            onReorder={
              complete
                ? async (ids) => {
                    await serversApi.sort(ids)
                    query.reload()
                  }
                : undefined
            }
            selection={{
              value: { ids: new Set(selected), all: false },
              onChange: setSelection,
              total: rows.length,
              actions: (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => setDialog({ kind: "batch", ids: selected })}
                  >
                    {t("批量修改")}
                  </Button>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() =>
                      setDialog({ kind: "reset-traffic", ids: selected })
                    }
                  >
                    {t("重置流量")}
                  </Button>
                  <Button
                    size="sm"
                    variant="destructive"
                    onClick={() => setDialog({ kind: "delete", ids: selected })}
                  >
                    {t("批量删除")}
                  </Button>
                </>
              ),
            }}
            columns={[
              {
                header: t("名称"),
                key: "name",
                sortable: true,
                cell: (server) => (
                  <ServerName
                    server={server}
                    parent={
                      server.parent_id === null
                        ? undefined
                        : names.get(server.parent_id)
                    }
                  />
                ),
              },
              {
                header: t("节点 ID"),
                key: "node_id",
                cell: (server) => server.node_id ?? "—",
              },
              {
                header: t("状态"),
                key: "state",
                cell: (server) => <ServerStateBadge state={server.state} />,
              },
              {
                header: t("启用"),
                key: "enabled",
                cell: (server) => (
                  <SwitchField
                    label=""
                    fieldClassName="-my-1.5 inline-flex min-w-11 justify-end gap-0"
                    aria-label={t("启用 {{name}}", { name: server.name })}
                    checked={server.enabled}
                    onChange={() =>
                      toggle(server, { enabled: !server.enabled })
                    }
                  />
                ),
              },
              {
                header: t("显示", { context: "column" }),
                key: "visible",
                cell: (server) => (
                  <SwitchField
                    label=""
                    fieldClassName="-my-1.5 inline-flex min-w-11 justify-end gap-0"
                    aria-label={t("显示 {{name}}", { name: server.name })}
                    checked={server.visible}
                    onChange={() =>
                      toggle(server, { visible: !server.visible })
                    }
                  />
                ),
              },
              {
                header: t("协议"),
                key: "protocol",
                cell: (server) => protocolNames[server.protocol],
              },
              {
                header: t("地址"),
                key: "address",
                hidden: true,
                long: true,
                cell: (server) => `${server.host}:${server.port}`,
              },
              {
                header: t("权限组"),
                key: "groups",
                hidden: true,
                long: true,
                cell: (server) =>
                  server.group_ids.length > 0 ? (
                    <Tags tags={groupNames(server)} />
                  ) : (
                    "—"
                  ),
              },
              {
                header: t("倍率"),
                key: "rate",
                sortable: true,
                cell: (server) => <ServerRate server={server} />,
              },
              {
                header: t("在线用户"),
                key: "online_users",
                sortable: true,
                cell: (server) => I18n.number(server.online_users),
              },
              {
                header: t("累计流量"),
                key: "traffic",
                sortable: true,
                cell: (server) => <ServerTraffic server={server} />,
              },
              {
                header: t("负载"),
                key: "load",
                hidden: true,
                cell: (server) =>
                  server.state !== "offline" && server.status ? (
                    <Load status={server.status} />
                  ) : (
                    "—"
                  ),
              },
            ]}
            actions={(server) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("详情 {{name}}", { name: server.name })}
                  onClick={() => setDialog({ kind: "detail", id: server.id })}
                >
                  {t("详情")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: server.name })}
                  onClick={() => setDialog({ kind: "edit", id: server.id })}
                >
                  {t("编辑")}
                </Button>
                <ActionMenu
                  label={t("更多操作 {{name}}", { name: server.name })}
                  actions={[
                    {
                      label: t("复制"),
                      onSelect: () =>
                        void perform(async () => {
                          await serversApi.copy(server.id)
                          Toast.success(t("已复制，新节点默认隐藏"))
                        }),
                    },
                    ...(server.parent_id === null
                      ? [
                          {
                            label: t("重置流量"),
                            onSelect: () =>
                              setDialog({
                                kind: "reset-traffic",
                                ids: [server.id],
                                name: server.name,
                              }),
                          },
                        ]
                      : []),
                    {
                      label: t("删除"),
                      destructive: true,
                      onSelect: () =>
                        setDialog({
                          kind: "delete",
                          ids: [server.id],
                          name: server.name,
                        }),
                    },
                  ]}
                />
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && renderDialog(dialog)}
    </>
  )
}

function FilterSelect({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: string
  options: [string, string][]
  onChange: (value: string) => void
}) {
  return (
    <SelectField
      label={label}
      value={value}
      onChange={(event) => onChange(event.target.value)}
    >
      <option value="">{t("全部")}</option>
      {options.map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </SelectField>
  )
}

function ServerName({
  server,
  parent,
}: {
  server: ServerSummary
  // 父节点名称，不是子节点时没有
  parent: string | undefined
}) {
  return (
    <span className="grid gap-1">
      <bdi>{server.name}</bdi>
      {parent !== undefined && (
        <span className="text-xs font-normal text-muted-foreground">
          {t("子节点，父节点：{{name}}", { name: parent })}
        </span>
      )}
      <Tags tags={server.tags} />
    </span>
  )
}
