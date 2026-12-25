import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { giftTemplatesApi, type GiftTemplate } from "../api/gift-cards"
import { plansApi } from "../api/plans"
import { useListParams } from "../use-list-params"
import { GenerateGiftCodesDialog } from "./GenerateGiftCodesDialog"
import { GiftRewards } from "./GiftRewards"
import { GiftTemplateForm, giftTypes } from "./GiftTemplateForm"
import { VisibleSwitch } from "./VisibleSwitch"

type TemplateDialog =
  | { kind: "create" }
  | { kind: "edit" | "generate" | "delete"; template: GiftTemplate }

export function GiftTemplates({
  onChange,
}: {
  // 模板增减或修改后调用，更新其他标签页的选项
  onChange: () => void
}) {
  const plans = useQuery((signal) => plansApi.list(signal), "", { retry: true })
  const { params, page, setPage, setFilter, setFilters } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    type: params.get("type") ?? "",
    enabled: params.get("enabled") ?? "",
  }
  const templates = useQuery(
    (signal) => giftTemplatesApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )
  const [dialog, setDialog] = useState<TemplateDialog>()
  const close = () => setDialog(undefined)
  // 换到兑换码标签页，不带入模板的筛选条件
  const openCodes = (values: Record<string, string>) =>
    setFilters({ q: "", type: "", enabled: "", tab: "codes", ...values })
  const done = () => {
    close()
    templates.reload()
    onChange()
  }

  return (
    <>
      <div className="mb-4 flex justify-end">
        <Button
          disabled={!plans.data}
          onClick={() => setDialog({ kind: "create" })}
        >
          {t("新建模板")}
        </Button>
      </div>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem_12rem]"
        count={[filter.type, filter.enabled].filter(Boolean).length}
        search={
          <SearchForm
            label={t("名称")}
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        <SelectField
          label={t("类型")}
          value={filter.type}
          onChange={({ target }) => setFilter("type", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(giftTypes).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("状态")}
          value={filter.enabled}
          onChange={({ target }) => setFilter("enabled", target.value)}
        >
          <option value="">{t("全部")}</option>
          <option value="true">{t("已启用")}</option>
          <option value="false">{t("已停用")}</option>
        </SelectField>
      </ListFilters>
      <QueryView query={templates}>
        {({ items, total }) => (
          <>
            <DataList
              name="gift-templates"
              label={t("模板")}
              rows={items}
              rowKey={(template) => template.id}
              empty={
                Object.values(filter).some(Boolean)
                  ? t("没有符合条件的模板")
                  : t("暂无模板")
              }
              columns={[
                {
                  header: t("名称"),
                  cell: (template) => <bdi>{template.name}</bdi>,
                },
                {
                  header: t("类型"),
                  key: "type",
                  cell: ({ type }) => t(giftTypes[type]),
                },
                {
                  header: t("奖励"),
                  key: "reward",
                  long: true,
                  cell: (template) => (
                    <GiftRewards {...template} random={template.pool.length} />
                  ),
                },
                {
                  header: t("启用"),
                  key: "enabled",
                  cell: (template) => (
                    <VisibleSwitch
                      name={template.name}
                      label={t("启用 {{name}}", { name: template.name })}
                      visible={template.enabled}
                      onChange={async (enabled) => {
                        await giftTemplatesApi.setEnabled(template.id, enabled)
                        templates.reload()
                        onChange()
                      }}
                    />
                  ),
                },
                {
                  header: t("兑换码"),
                  key: "codes",
                  cell: ({ codes }) => I18n.number(codes),
                },
                {
                  header: t("兑换次数"),
                  key: "usages",
                  cell: ({ usages }) => I18n.number(usages),
                },
                {
                  header: t("排序"),
                  key: "sort",
                  hidden: true,
                  cell: ({ sort }) => I18n.number(sort),
                },
                {
                  header: t("创建时间"),
                  key: "created_at",
                  hidden: true,
                  cell: ({ created_at }) => <DateTimeText iso={created_at} />,
                },
              ]}
              actions={(template) => (
                <>
                  {template.enabled && (
                    <Button
                      size="sm"
                      variant="outline"
                      aria-label={t("为 {{name}} 生成兑换码", {
                        name: template.name,
                      })}
                      onClick={() => setDialog({ kind: "generate", template })}
                    >
                      {t("生成")}
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={t("编辑 {{name}}", { name: template.name })}
                    disabled={!plans.data}
                    onClick={() => setDialog({ kind: "edit", template })}
                  >
                    {t("编辑")}
                  </Button>
                  <ActionMenu
                    label={t("更多操作 {{name}}", { name: template.name })}
                    actions={[
                      {
                        label: t("查看兑换码"),
                        onSelect: () =>
                          openCodes({ template_id: String(template.id) }),
                      },
                      {
                        label: t("删除"),
                        destructive: true,
                        onSelect: () => setDialog({ kind: "delete", template }),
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
      {dialog?.kind === "create" && (
        <GiftTemplateForm
          plans={plans.data ?? []}
          onDone={done}
          onClose={close}
        />
      )}
      {dialog?.kind === "edit" && (
        <GiftTemplateForm
          template={dialog.template}
          plans={plans.data ?? []}
          onDone={done}
          onClose={close}
        />
      )}
      {dialog?.kind === "generate" && (
        <GenerateGiftCodesDialog
          templates={[dialog.template]}
          templateId={dialog.template.id}
          onDone={(batch) => {
            done()
            Toast.success(t("已生成"))
            openCodes({ batch_id: String(batch) })
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "delete" && (
        <ConfirmDialog
          title={t("删除模板“{{name}}”？", { name: dialog.template.name })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={close}
          onConfirm={async () => {
            await giftTemplatesApi.delete(dialog.template.id)
            done()
          }}
        />
      )}
    </>
  )
}
