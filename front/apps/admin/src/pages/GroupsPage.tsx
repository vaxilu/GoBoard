import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import { InputField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { useState } from "react"
import { Link } from "react-router"

import { groupsApi, type Group } from "../api/groups"
import { UserConditions } from "../user-conditions"

type GroupDialog =
  | { kind: "create" }
  | { kind: "edit"; group: Group }
  | { kind: "delete"; group: Group }

export function GroupsPage() {
  const groups = useQuery((signal) => groupsApi.list(signal))
  const [dialog, setDialog] = useState<GroupDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    groups.reload()
  }

  return (
    <>
      <PageHeader title={t("权限组")}>
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建权限组")}
        </Button>
      </PageHeader>
      <QueryView query={groups}>
        {(items) => (
          <DataList
            label={t("权限组")}
            rows={items}
            rowKey={(group) => group.id}
            empty={t("暂无权限组")}
            columns={[
              { header: t("名称"), cell: (group) => group.name },
              { header: t("节点数"), cell: (group) => group.server_count },
              { header: t("套餐数"), cell: (group) => group.plan_count },
              {
                header: t("用户数"),
                cell: (group) =>
                  group.user_count === 0 ? (
                    I18n.number(0)
                  ) : (
                    <Link
                      className="inline-flex min-h-11 min-w-11 items-center underline underline-offset-4 compact:min-h-0"
                      to={UserConditions.link("group_id", group.id)}
                    >
                      {I18n.number(group.user_count)}
                    </Link>
                  ),
              },
            ]}
            actions={(group) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: group.name })}
                  onClick={() => setDialog({ kind: "edit", group })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  aria-label={t("删除 {{name}}", { name: group.name })}
                  onClick={() => setDialog({ kind: "delete", group })}
                >
                  {t("删除")}
                </Button>
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && <GroupDialogs dialog={dialog} onDone={done} onClose={close} />}
    </>
  )
}

function GroupDialogs({
  dialog,
  onDone,
  onClose,
}: {
  dialog: GroupDialog
  onDone: () => void
  onClose: () => void
}) {
  switch (dialog.kind) {
    case "create":
    case "edit": {
      const group = dialog.kind === "edit" ? dialog.group : undefined
      return (
        <FormModal
          title={group ? t("编辑权限组") : t("新建权限组")}
          onClose={onClose}
          onSubmit={async (values) => {
            const input = { name: values.text("name") }
            if (group) await groupsApi.update(group.id, input)
            else await groupsApi.create(input)
            onDone()
          }}
        >
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("名称")}
            name="name"
            defaultValue={group?.name}
            maxLength={64}
            required
          />
        </FormModal>
      )
    }
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除权限组“{{name}}”？", { name: dialog.group.name })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={onClose}
          onConfirm={async () => {
            await groupsApi.delete(dialog.group.id)
            onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}
