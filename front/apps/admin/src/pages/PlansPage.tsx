import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { SwitchField } from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { periodNames, periods } from "@goboard/shared/lib/billing"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Limit, Traffic } from "@goboard/shared/lib/units"
import { useState } from "react"

import { groupsApi, type Group } from "../api/groups"
import { plansApi, type Plan, type PlanSwitches } from "../api/plans"
import { resetMethods } from "../reset-methods"
import { useListParams } from "../use-list-params"
import { PlanForm } from "./PlanForm"

const switches: Record<keyof PlanSwitches, string> = {
  visible: msg("显示"),
  sellable: msg("允许购买"),
  renewable: msg("允许续费"),
}

type PlanDialog =
  { kind: "create" } | { kind: "edit" | "copy" | "delete"; plan: Plan }

export function PlansPage() {
  const query = useQuery(async (signal) => {
    const [plans, groups] = await Promise.all([
      plansApi.list(signal),
      groupsApi.list(signal),
    ])
    return { plans, groups }
  })
  const { params, setFilter } = useListParams()
  const search = params.get("q") ?? ""
  const matches = ({ name, group_name, tags }: Plan) =>
    [name, group_name, ...tags].some((text) =>
      text.toLowerCase().includes(search.toLowerCase())
    )
  const [dialog, setDialog] = useState<PlanDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }
  const [switching, setSwitching] = useState(false)

  async function toggle(plan: Plan, name: keyof PlanSwitches) {
    // 接口一次提交三个开关，上一次的结果显示前不能再切换
    if (switching || query.pending) return
    const { visible, sellable, renewable } = plan
    setSwitching(true)
    try {
      await plansApi.setSwitches(plan.id, {
        visible,
        sellable,
        renewable,
        [name]: !plan[name],
      })
    } catch (error) {
      Toast.error(ApiError.messageOf(error))
    }
    setSwitching(false)
    query.reload()
  }

  return (
    <>
      <PageHeader title={t("套餐")}>
        <Button
          disabled={!query.data}
          onClick={() => setDialog({ kind: "create" })}
        >
          {t("新建套餐")}
        </Button>
      </PageHeader>
      <SearchForm
        className="mb-4 sm:max-w-80"
        label={t("搜索套餐")}
        value={search}
        onSearch={(q) => setFilter("q", q)}
      />
      <QueryView query={query}>
        {({ plans }) => (
          <DataList
            name="plans"
            label={t("套餐")}
            rows={plans.filter(matches)}
            rowKey={(plan) => plan.id}
            empty={search ? t("没有符合条件的套餐") : t("暂无套餐")}
            // 排序需要提交全部套餐，搜索时只有一部分
            onReorder={
              search
                ? undefined
                : async (ids) => {
                    await plansApi.sort(ids)
                    query.reload()
                  }
            }
            columns={[
              { header: t("名称"), cell: (plan) => <bdi>{plan.name}</bdi> },
              {
                header: t("价格"),
                key: "prices",
                cell: (plan) => <PriceList plan={plan} />,
              },
              ...Object.entries(switches).map(([key, label]) => {
                const name = key as keyof PlanSwitches
                return {
                  header: t(label),
                  key,
                  cell: (plan: Plan) => (
                    <SwitchField
                      label=""
                      fieldClassName="inline-flex min-w-11 gap-0 align-middle max-xl:justify-end"
                      aria-label={`${t(label)} ${plan.name}`}
                      checked={plan[name]}
                      onChange={() => void toggle(plan, name)}
                    />
                  ),
                }
              }),
              {
                header: t("用户数"),
                key: "users",
                cell: (plan) => <UserCount plan={plan} />,
              },
              {
                header: t("权限组", { context: "item" }),
                key: "group",
                long: true,
                cell: (plan) => plan.group_name,
              },
              {
                header: t("流量"),
                key: "traffic",
                cell: (plan) => Traffic.format(plan.traffic_limit),
              },
              {
                header: t("限速"),
                key: "speed",
                hidden: true,
                cell: (plan) => Limit.speed(plan.speed_limit),
              },
              {
                header: t("设备数"),
                key: "devices",
                hidden: true,
                cell: (plan) => Limit.devices(plan.device_limit),
              },
              {
                header: t("流量重置"),
                key: "reset",
                hidden: true,
                cell: (plan) => t(resetMethods[plan.reset_method]),
              },
            ]}
            actions={(plan) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: plan.name })}
                  onClick={() => setDialog({ kind: "edit", plan })}
                >
                  {t("编辑")}
                </Button>
                <ActionMenu
                  label={t("更多操作 {{name}}", { name: plan.name })}
                  actions={[
                    {
                      label: t("复制"),
                      onSelect: () => setDialog({ kind: "copy", plan }),
                    },
                    {
                      label: t("删除"),
                      destructive: true,
                      onSelect: () => setDialog({ kind: "delete", plan }),
                    },
                  ]}
                />
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && query.data && (
        <PlanDialogs
          dialog={dialog}
          groups={query.data.groups}
          nextSort={
            Math.max(-1, ...query.data.plans.map(({ sort }) => sort)) + 1
          }
          onDone={done}
          onClose={close}
        />
      )}
    </>
  )
}

function PriceList({ plan }: { plan: Plan }) {
  const priced = periods.filter((period) => plan.prices[period] !== undefined)
  if (priced.length === 0) return "—"
  return (
    <ul className="tabular-nums">
      {priced.map((period) => (
        <li key={period}>
          {t(periodNames[period])} {Money.format(plan.prices[period]!)}
        </li>
      ))}
    </ul>
  )
}

function UserCount({ plan }: { plan: Plan }) {
  return (
    <span className="tabular-nums">
      {t("{{active}} 有效 / {{total}}", {
        active: plan.active_user_count,
        total: plan.user_count,
      })}
      {plan.capacity !== null && (
        <span className="block text-muted-foreground">
          {t("上限 {{number}}", { number: I18n.number(plan.capacity) })}
        </span>
      )}
    </span>
  )
}

function PlanDialogs({
  dialog,
  groups,
  nextSort,
  onDone,
  onClose,
}: {
  dialog: PlanDialog
  groups: Group[]
  // 新套餐排在最后
  nextSort: number
  onDone: () => void
  onClose: () => void
}) {
  const props = { groups, onDone, onClose }
  switch (dialog.kind) {
    case "create":
      return <PlanForm name="" sort={nextSort} {...props} />
    case "copy":
      return (
        <PlanForm
          plan={dialog.plan}
          name={t("{{name}} 副本", { name: dialog.plan.name.slice(0, 60) })}
          sort={nextSort}
          {...props}
        />
      )
    case "edit":
      return (
        <PlanForm
          plan={dialog.plan}
          editing={dialog.plan}
          name={dialog.plan.name}
          sort={dialog.plan.sort}
          {...props}
        />
      )
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除套餐“{{name}}”？", { name: dialog.plan.name })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={onClose}
          onConfirm={async () => {
            await plansApi.delete(dialog.plan.id)
            onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}
