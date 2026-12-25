import type { ReactNode } from "react"

import type { OrderAmounts, OrderStatus } from "../lib/billing"
import { msg, t } from "../lib/i18n"
import { Money } from "../lib/money"
import { Details } from "./page"
import { Badge, type Tone } from "./status-badge"

export const orderStatuses: Record<OrderStatus, { tone: Tone; label: string }> =
  {
    pending: { tone: "warning", label: msg("待支付") },
    processing: { tone: "warning", label: msg("开通中") },
    completed: { tone: "good", label: msg("已完成") },
    cancelled: { tone: "neutral", label: msg("已取消") },
    surplused: { tone: "neutral", label: msg("已折抵") },
  }

export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  const { tone, label } = orderStatuses[status]
  return <Badge tone={tone}>{t(label)}</Badge>
}

// 从原价到应付金额的明细，为 0 的项不显示。subtotal 表示页面另有突出显示的应付总额
export function OrderAmountDetails({
  order,
  subtotal = false,
}: {
  order: OrderAmounts
  subtotal?: boolean
}) {
  const handling = order.handling_amount ?? 0
  const rows: [string, number][] = [
    [t("优惠券", { context: "item" }), -order.coupon_discount],
    [t("专属折扣"), -order.user_discount],
    [t("原套餐折抵"), order.surplus_credit - order.surplus_amount],
    [t("余额抵扣"), -order.balance_amount],
    [t("手续费"), handling],
  ]
  const items: [string, ReactNode][] = rows
    .filter(([, cents]) => cents !== 0)
    .map(([label, cents]) => [label, Money.format(cents)])

  return (
    <div className="grid gap-3 tabular-nums">
      <Details items={[[t("原价"), Money.format(order.price)], ...items]} />
      <div className="border-t pt-3">
        <Details
          items={[
            [
              subtotal ? t("订单金额") : t("应付金额"),
              <span className={subtotal ? undefined : "text-lg font-semibold"}>
                {Money.format(order.total_amount + handling)}
              </span>,
            ],
          ]}
        />
      </div>
      {order.surplus_credit > 0 && (
        <Details
          items={[[t("开通后存入余额"), Money.format(order.surplus_credit)]]}
        />
      )}
    </div>
  )
}
