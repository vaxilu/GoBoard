import { Button } from "@goboard/shared/components/button"
import { DateField, SelectField } from "@goboard/shared/components/fields"
import { FilterMenu } from "@goboard/shared/components/filter-menu"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { orderStatuses } from "@goboard/shared/components/order"
import { PageHeader } from "@goboard/shared/components/page"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { orderTypeNames, periodNames } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { commissionStatuses } from "../api/orders"
import { paymentsApi } from "../api/payments"
import { plansApi } from "../api/plans"
import { useListParams } from "../use-list-params"
import { AssignOrderDialog } from "./AssignOrderDialog"
import { OrderList } from "./OrderList"

export function OrdersPage() {
  const { params, setFilter } = useListParams()
  const param = (name: string) => params.get(name) ?? ""
  const filter = {
    q: param("q"),
    type: param("type"),
    period: param("period"),
    status: param("status"),
    plan_id: param("plan_id"),
    payment_id: param("payment_id"),
    user_id: param("user_id"),
    inviter: param("inviter"),
    has_commission: param("has_commission"),
    commission_status: param("commission_status"),
    from: param("from"),
    to: param("to"),
  }
  const plans = useQuery((signal) => plansApi.list(signal))
  const payments = useQuery((signal) => paymentsApi.list(signal))
  const [assigning, setAssigning] = useState(false)
  // 分配订单后递增，使列表重新读取
  const [version, setVersion] = useState(0)

  // 选中的多项在地址栏中以逗号分隔，原样传给接口
  const menu = (
    name:
      | "status"
      | "type"
      | "period"
      | "plan_id"
      | "payment_id"
      | "commission_status",
    label: string,
    options: [string, string][]
  ) => (
    <FilterMenu
      label={label}
      options={options}
      value={filter[name].split(",").filter(Boolean)}
      onChange={(value) => setFilter(name, value.join(","))}
    />
  )
  const translated = (names: Record<string, string>) =>
    Object.entries(names).map(([value, name]): [string, string] => [
      value,
      t(name),
    ])

  return (
    <>
      <PageHeader title={t("订单")}>
        <Button disabled={!plans.data} onClick={() => setAssigning(true)}>
          {t("分配订单")}
        </Button>
      </PageHeader>
      <ListFilters
        className="lg:grid-cols-3 xl:grid-cols-[minmax(0,24rem)_repeat(3,minmax(0,1fr))]"
        count={
          [
            filter.status,
            filter.type,
            filter.period,
            filter.plan_id,
            filter.payment_id,
            filter.inviter,
            filter.from,
            filter.to,
            filter.has_commission,
            filter.commission_status,
          ].filter(Boolean).length
        }
        search={
          <SearchForm
            label={t("订单号或流水号开头、邮箱")}
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        {menu(
          "status",
          t("状态"),
          Object.entries(orderStatuses).map(([value, { label }]) => [
            value,
            t(label),
          ])
        )}
        {menu("type", t("类型"), translated(orderTypeNames))}
        {menu("period", t("周期"), translated(periodNames))}
        {menu(
          "plan_id",
          t("套餐", { context: "item" }),
          (plans.data ?? []).map(({ id, name }) => [String(id), name])
        )}
        {menu(
          "payment_id",
          t("支付方式", { context: "item" }),
          (payments.data ?? []).map(({ id, name }) => [String(id), name])
        )}
        <DateField
          label={t("开始日期")}
          value={filter.from}
          max={filter.to}
          onChange={(day) => setFilter("from", day)}
        />
        <DateField
          label={t("结束日期")}
          value={filter.to}
          min={filter.from || undefined}
          onChange={(day) => setFilter("to", day)}
        />
        <SelectField
          label={t("佣金")}
          value={filter.has_commission}
          onChange={({ target }) => setFilter("has_commission", target.value)}
        >
          <option value="">{t("全部")}</option>
          <option value="true">{t("有佣金")}</option>
        </SelectField>
        {menu(
          "commission_status",
          t("佣金状态"),
          translated(commissionStatuses)
        )}
        <SearchForm
          landmark={false}
          className="col-span-2"
          label={t("邀请人完整邮箱")}
          inputMode="email"
          value={filter.inviter}
          onSearch={(inviter) => setFilter("inviter", inviter)}
        />
      </ListFilters>
      <OrderList
        key={version}
        filter={filter}
        onClearUser={() => setFilter("user_id", "")}
      />
      {assigning && (
        <AssignOrderDialog
          plans={plans.data ?? []}
          onDone={() => {
            setAssigning(false)
            setVersion((value) => value + 1)
          }}
          onClose={() => setAssigning(false)}
        />
      )}
    </>
  )
}
