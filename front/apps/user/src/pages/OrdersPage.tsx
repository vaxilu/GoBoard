import { buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { SelectField } from "@goboard/shared/components/fields"
import {
  orderStatuses,
  OrderStatusBadge,
} from "@goboard/shared/components/order"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useListParams } from "@goboard/shared/hooks/use-list-params"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { periodNames } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Link } from "react-router"

import { ordersApi, type Order } from "../api/orders"

export function OrdersPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const status = params.get("status") ?? ""
  const orders = useQuery(
    (signal) => ordersApi.list(page, status, signal),
    `${page} ${status}`
  )

  return (
    <>
      <PageHeader title={t("订单")} />
      <SelectField
        label={t("状态")}
        fieldClassName="mb-4 sm:max-w-48"
        value={status}
        onChange={({ target }) => setFilter("status", target.value)}
      >
        <option value="">{t("全部")}</option>
        {Object.entries(orderStatuses).map(([value, { label }]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      <QueryView query={orders}>
        {({ items, total }) => (
          <>
            {items.length === 0 ? (
              <EmptyState
                action={
                  <Link to="/plans" className={buttonVariants()}>
                    {t("选购套餐")}
                  </Link>
                }
              >
                {t("暂无订单")}
              </EmptyState>
            ) : (
              <ul className="grid gap-3">
                {items.map((order) => (
                  <li key={order.order_no} className="min-w-0">
                    <OrderItem order={order} />
                  </li>
                ))}
              </ul>
            )}
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
    </>
  )
}

function OrderItem({ order }: { order: Order }) {
  // 待支付时手续费随支付方式变化，不计入，与订单页和首页一致
  const handling = order.status === "pending" ? 0 : order.handling_amount
  return (
    <Link
      to={`/orders/${order.order_no}`}
      className="block rounded-xl outline-none focus-visible:ring-3 focus-visible:ring-ring/60"
    >
      <Card className="transition-colors hover:bg-muted/50">
        <CardContent className="grid gap-2">
          <span className="flex items-start justify-between gap-3">
            <span className="min-w-0 text-base font-medium wrap-anywhere">
              <bdi>{order.plan_name}</bdi> · {t(periodNames[order.period])}
            </span>
            <OrderStatusBadge status={order.status} />
          </span>
          <span className="flex flex-wrap items-end justify-between gap-x-4 gap-y-1 text-muted-foreground">
            <span className="min-w-0">
              <span className="block font-mono text-xs wrap-anywhere">
                {order.order_no}
              </span>
              <DateTimeText iso={order.created_at} />
            </span>
            <span className="ms-auto grid justify-items-end tabular-nums">
              <span className="text-base font-semibold text-foreground">
                {Money.format(order.total_amount + handling)}
              </span>
              {order.balance_amount > 0 && (
                <span>
                  {t("余额抵扣")} {Money.format(order.balance_amount)}
                </span>
              )}
            </span>
          </span>
        </CardContent>
      </Card>
    </Link>
  )
}
