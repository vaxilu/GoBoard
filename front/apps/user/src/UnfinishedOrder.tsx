import { buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { periodNames } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Link } from "react-router"

import { ordersApi, type Order } from "./api/orders"

// 待支付或开通中的订单，此时不能再下单
export function useUnfinishedOrder(): Order | undefined {
  return useQuery((signal) => ordersApi.unfinished(signal)).data
}

export function UnfinishedOrderNotice({ order }: { order: Order }) {
  const pending = order.status === "pending"
  const values = {
    plan: order.plan_name,
    period: t(periodNames[order.period]),
  }
  return (
    <Card>
      <CardContent className="flex flex-wrap items-center justify-between gap-3">
        <p className="min-w-0 wrap-anywhere">
          {pending
            ? t("待支付订单：{{plan}} · {{period}}，{{amount}}", {
                ...values,
                amount: Money.format(order.total_amount),
              })
            : t("订单开通中：{{plan}} · {{period}}", values)}
        </p>
        <Link to={`/orders/${order.order_no}`} className={buttonVariants()}>
          {pending ? t("去支付") : t("查看订单")}
        </Link>
      </CardContent>
    </Card>
  )
}
