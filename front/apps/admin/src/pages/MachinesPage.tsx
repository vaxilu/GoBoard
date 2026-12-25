import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MultiSelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { OnlineBadge, Tags } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { machinesApi, type Machine } from "../api/machines"
import { serversApi, type ServerSummary } from "../api/servers"
import { MachineDetailModal } from "./MachineDetailModal"
import { Load } from "./server-parts"

type MachineDialog =
  | { kind: "create" }
  | { kind: "detail"; id: number }
  | { kind: "edit" | "delete"; machine: Machine }

const isOnline = (machine: Machine) =>
  machine.servers.some(({ state }) => state !== "offline")

export function MachinesPage() {
  const query = useQuery(async (signal) => {
    const [machines, servers] = await Promise.all([
      machinesApi.list(signal),
      serversApi.list(signal),
    ])
    return { machines, servers }
  })
  const [dialog, setDialog] = useState<MachineDialog>()
  useAutoRefresh(query, dialog !== undefined)

  const options = {
    machines: query.data?.machines ?? [],
    servers: query.data?.servers ?? [],
  }
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  async function toggle({ id, name, notes, enabled }: Machine) {
    try {
      await machinesApi.update(id, { name, notes, enabled: !enabled })
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
    query.reload()
  }

  function renderDialog(dialog: MachineDialog) {
    switch (dialog.kind) {
      case "create":
        return (
          <MachineFormModal
            {...options}
            onClose={close}
            // 新建后直接显示安装命令
            onDone={(id) => {
              done()
              setDialog({ kind: "detail", id })
            }}
          />
        )
      case "edit":
        return (
          <MachineFormModal
            {...options}
            machine={dialog.machine}
            onClose={close}
            onDone={done}
          />
        )
      case "detail":
        return <MachineDetailModal id={dialog.id} onClose={close} />
      case "delete":
        return (
          <ConfirmDialog
            title={t("删除机器“{{name}}”？", { name: dialog.machine.name })}
            description={t(
              "机器上的 soga 将立即断开对接，它的节点会保留，不再属于任何机器。"
            )}
            confirmLabel={t("删除")}
            onClose={close}
            onConfirm={async () => {
              await machinesApi.delete(dialog.machine.id)
              done()
            }}
          />
        )
      default:
        return dialog satisfies never
    }
  }

  return (
    <>
      <PageHeader title={t("机器")}>
        <Button
          disabled={!query.data}
          onClick={() => setDialog({ kind: "create" })}
        >
          {t("新建机器")}
        </Button>
      </PageHeader>
      <QueryView query={query}>
        {({ machines }) => (
          <DataList
            name="machines"
            label={t("机器")}
            rows={machines}
            rowKey={(machine) => machine.id}
            empty={t("暂无机器")}
            columns={[
              {
                header: t("名称"),
                cell: (machine) => <bdi>{machine.name}</bdi>,
              },
              {
                header: t("状态"),
                key: "state",
                cell: (machine) => <OnlineBadge online={isOnline(machine)} />,
              },
              {
                header: t("启用"),
                key: "enabled",
                cell: (machine) => (
                  <SwitchField
                    label=""
                    fieldClassName="-my-1.5 inline-flex min-w-11 justify-end gap-0"
                    aria-label={t("启用 {{name}}", { name: machine.name })}
                    checked={machine.enabled}
                    onChange={() => void toggle(machine)}
                  />
                ),
              },
              {
                header: t("节点"),
                key: "servers",
                long: true,
                cell: ({ servers }) =>
                  servers.length > 0 ? (
                    <Tags tags={servers.map(({ name }) => name)} />
                  ) : (
                    "—"
                  ),
              },
              {
                header: t("负载"),
                key: "load",
                cell: (machine) =>
                  isOnline(machine) && machine.status ? (
                    <Load status={machine.status} />
                  ) : (
                    "—"
                  ),
              },
              {
                header: t("最近在线"),
                key: "last_seen",
                cell: ({ last_seen_at }) =>
                  last_seen_at === null ? (
                    t("从未对接")
                  ) : (
                    <DateTimeText iso={last_seen_at} />
                  ),
              },
              {
                header: t("备注"),
                key: "notes",
                hidden: true,
                long: true,
                cell: ({ notes }) => (
                  <span className="whitespace-pre-line">{notes || "—"}</span>
                ),
              },
            ]}
            actions={(machine) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("详情 {{name}}", { name: machine.name })}
                  onClick={() => setDialog({ kind: "detail", id: machine.id })}
                >
                  {t("详情")}
                </Button>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: machine.name })}
                  onClick={() => setDialog({ kind: "edit", machine })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  aria-label={t("删除 {{name}}", { name: machine.name })}
                  onClick={() => setDialog({ kind: "delete", machine })}
                >
                  {t("删除")}
                </Button>
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && renderDialog(dialog)}
    </>
  )
}

function MachineFormModal({
  machine,
  machines,
  servers,
  onDone,
  onClose,
}: {
  machine?: Machine
  machines: Machine[]
  servers: ServerSummary[]
  onDone: (id: number) => void
  onClose: () => void
}) {
  // 子节点没有自己的 soga，不能属于机器
  const options = servers
    .filter(({ parent_id }) => parent_id === null)
    .map(({ id, name, machine_id }) => {
      const other = machines.find(
        (item) => item.id === machine_id && item.id !== machine?.id
      )
      return {
        value: id,
        label: other
          ? t("{{name}}（现属于机器“{{machine}}”）", {
              name,
              machine: other.name,
            })
          : name,
      }
    })

  return (
    <FormModal
      title={machine ? t("编辑机器") : t("新建机器")}
      onClose={onClose}
      onSubmit={async (values) => {
        const input = {
          name: values.text("name"),
          notes: values.lines("notes").join("\n"),
          enabled: values.checked("enabled"),
          server_ids: values.list("server_ids").map(Number),
        }
        if (machine) {
          await machinesApi.update(machine.id, input)
          onDone(machine.id)
        } else {
          onDone((await machinesApi.create(input)).id)
        }
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("名称")}
        name="name"
        defaultValue={machine?.name}
        maxLength={64}
        required
      />
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("备注")}
        name="notes"
        defaultValue={machine?.notes}
        maxLength={500}
      />
      <MultiSelectField
        fieldClassName="sm:col-span-2"
        label={t("节点")}
        name="server_ids"
        options={options}
        defaultValues={machine?.servers.map(({ id }) => id)}
      />
      <SwitchField
        label={t("启用")}
        name="enabled"
        defaultChecked={machine?.enabled ?? true}
      />
    </FormModal>
  )
}
