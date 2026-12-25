import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge, type Tone } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { X } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"

import {
  giftCodesApi,
  type GiftCode,
  type GiftCodeStatus,
  type GiftTemplateOption,
} from "../api/gift-cards"
import { useListParams } from "../use-list-params"
import { CopyableCode } from "./CopyableCode"
import { GenerateGiftCodesDialog } from "./GenerateGiftCodesDialog"
import { GiftRewards } from "./GiftRewards"
import { giftTypes } from "./GiftTemplateForm"
import { QuickExpiryField } from "./QuickExpiryField"
import { TemplateFilter } from "./TemplateFilter"
import { UserLink } from "./UserLink"

const statuses: Record<GiftCodeStatus, { tone: Tone; label: string }> = {
  available: { tone: "good", label: msg("可使用") },
  used: { tone: "neutral", label: msg("已用完") },
  expired: { tone: "warning", label: msg("已过期") },
  disabled: { tone: "neutral", label: msg("已停用") },
}

type CodeDialog =
  { kind: "generate" } | { kind: "edit" | "delete"; code: GiftCode }

export function GiftCodes({ templates }: { templates: GiftTemplateOption[] }) {
  const { params, page, setPage, setFilter, setFilters } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    template_id: params.get("template_id") ?? "",
    batch_id: params.get("batch_id") ?? "",
    status: params.get("status") ?? "",
  }
  const codes = useQuery(
    (signal) => giftCodesApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )
  const exporting = useAction()
  const [dialog, setDialog] = useState<CodeDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    codes.reload()
  }

  async function toggle({ id, enabled }: GiftCode) {
    try {
      await giftCodesApi.setEnabled(id, !enabled)
      codes.reload()
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
  }

  return (
    <>
      <div className="mb-4 flex flex-wrap justify-end gap-2">
        <Button
          variant="outline"
          disabled={exporting.pending || !codes.data?.total}
          onClick={() =>
            void exporting.run(async () => {
              try {
                await giftCodesApi.export(filter)
              } catch (error) {
                Toast.error(ApiError.messageOf(error))
              }
            })
          }
        >
          {exporting.pending ? t("导出中…") : t("导出 CSV")}
        </Button>
        <Button
          disabled={!templates.some(({ enabled }) => enabled)}
          onClick={() => setDialog({ kind: "generate" })}
        >
          {t("生成兑换码")}
        </Button>
      </div>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem_12rem]"
        count={[filter.template_id, filter.status].filter(Boolean).length}
        search={
          <SearchForm
            label={t("兑换码", { context: "item" })}
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        <TemplateFilter templates={templates} />
        <SelectField
          label={t("状态")}
          value={filter.status}
          onChange={({ target }) => setFilter("status", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(statuses).map(([value, { label }]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      {filter.batch_id && (
        <Button
          variant="outline"
          className="mb-4"
          onClick={() => setFilter("batch_id", "")}
        >
          {t("批次 {{id}}", { id: filter.batch_id })}
          <X aria-label={t("清除")} />
        </Button>
      )}
      <QueryView query={codes}>
        {({ items, total }) => (
          <>
            <DataList
              name="gift-codes"
              label={t("兑换码")}
              rows={items}
              rowKey={(code) => code.id}
              empty={
                Object.values(filter).some(Boolean)
                  ? t("没有符合条件的兑换码")
                  : t("暂无兑换码")
              }
              columns={[
                {
                  header: t("兑换码", { context: "item" }),
                  cell: ({ code }) => <CopyableCode code={code} />,
                },
                {
                  header: t("模板", { context: "item" }),
                  key: "template",
                  long: true,
                  cell: ({ template_name, type }) => (
                    <>
                      <bdi>{template_name}</bdi>
                      <span className="block text-muted-foreground">
                        {t(giftTypes[type])}
                      </span>
                    </>
                  ),
                },
                {
                  header: t("奖励"),
                  key: "reward",
                  long: true,
                  cell: (code) => <GiftRewards {...code} />,
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: ({ status }) => (
                    <Badge tone={statuses[status].tone}>
                      {t(statuses[status].label)}
                    </Badge>
                  ),
                },
                {
                  header: t("已用次数"),
                  key: "used",
                  cell: (code) => <UsedCount code={code} />,
                },
                {
                  header: t("最近使用者"),
                  key: "last_user",
                  long: true,
                  cell: (code) =>
                    code.last_used_at === null ? (
                      "—"
                    ) : (
                      <UserLink
                        id={code.last_user_id}
                        email={code.last_user_email}
                      />
                    ),
                },
                {
                  header: t("最近使用时间"),
                  key: "last_used_at",
                  cell: ({ last_used_at }) =>
                    last_used_at === null ? (
                      "—"
                    ) : (
                      <DateTimeText iso={last_used_at} />
                    ),
                },
                {
                  header: t("到期时间"),
                  key: "expires_at",
                  cell: ({ expires_at }) =>
                    expires_at === null ? (
                      t("长期有效")
                    ) : (
                      <DateTimeText iso={expires_at} />
                    ),
                },
                {
                  header: t("批次"),
                  key: "batch",
                  hidden: true,
                  cell: ({ batch_id }) => batch_id,
                },
                {
                  header: t("创建时间"),
                  key: "created_at",
                  hidden: true,
                  cell: ({ created_at }) => <DateTimeText iso={created_at} />,
                },
              ]}
              actions={(code) => (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={t("编辑 {{name}}", { name: code.code })}
                    onClick={() => setDialog({ kind: "edit", code })}
                  >
                    {t("编辑")}
                  </Button>
                  <ActionMenu
                    label={t("更多操作 {{name}}", { name: code.code })}
                    actions={[
                      {
                        label: code.enabled ? t("停用") : t("启用"),
                        onSelect: () => void toggle(code),
                      },
                      {
                        label: t("删除"),
                        destructive: true,
                        onSelect: () => setDialog({ kind: "delete", code }),
                      },
                    ]}
                  />
                </>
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
      {dialog?.kind === "generate" && (
        <GenerateGiftCodesDialog
          templates={templates.filter(({ enabled }) => enabled)}
          templateId={
            templates.find(
              ({ id, enabled }) => enabled && String(id) === filter.template_id
            )?.id
          }
          onDone={(batch) => {
            done()
            Toast.success(t("已生成"))
            setFilters({
              q: "",
              template_id: "",
              status: "",
              batch_id: String(batch),
            })
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "edit" && (
        <CodeForm code={dialog.code} onDone={done} onClose={close} />
      )}
      {dialog?.kind === "delete" && (
        <ConfirmDialog
          title={t("删除兑换码“{{code}}”？", { code: dialog.code.code })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await giftCodesApi.delete(dialog.code.id)
            done()
          }}
        />
      )}
    </>
  )
}

// 可供多人使用的兑换码，点击次数查看它的使用记录
function UsedCount({
  code: { code, used_count, max_uses },
}: {
  code: GiftCode
}) {
  const text = `${I18n.number(used_count)} / ${I18n.number(max_uses)}`
  if (max_uses === 1 || used_count === 0) return text
  return (
    <Link
      to={`?${new URLSearchParams({ tab: "usages", q: code }).toString()}`}
      aria-label={t("{{text}}，查看使用记录", { text })}
      className="-my-3 inline-block py-3 underline compact:my-0 compact:py-0"
    >
      {text}
    </Link>
  )
}

function CodeForm({
  code,
  onDone,
  onClose,
}: {
  code: GiftCode
  onDone: () => void
  onClose: () => void
}) {
  return (
    <FormModal
      title={t("编辑兑换码")}
      onClose={onClose}
      onSubmit={async (values) => {
        await giftCodesApi.update(code.id, {
          enabled: values.checked("enabled"),
          max_uses: values.number("max_uses"),
          expires_at: values.dateTime("expires_at", code.expires_at),
        })
        onDone()
      }}
    >
      <p className="font-mono wrap-anywhere sm:col-span-2">{code.code}</p>
      <InputField
        label={t("可用次数")}
        name="max_uses"
        type="number"
        inputMode="numeric"
        min={Math.max(1, code.used_count)}
        max={1_000_000}
        defaultValue={code.max_uses}
        required
      />
      <QuickExpiryField
        label={t("到期时间")}
        name="expires_at"
        defaultIso={code.expires_at}
      />
      <SwitchField
        label={t("启用")}
        name="enabled"
        defaultChecked={code.enabled}
      />
    </FormModal>
  )
}
