import { Button } from "@goboard/shared/components/button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { FormError } from "@goboard/shared/components/fields"
import {
  OrderAmountDetails,
  OrderStatusBadge,
} from "@goboard/shared/components/order"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { orderTypeNames, periodNames } from "@goboard/shared/lib/billing"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState, type ReactNode } from "react"

import {
  ordersApi,
  type OrderDetail,
  type SyncResult,
  type TransactionUsage,
} from "../api/orders"
import { OrderCommission } from "./OrderCommission"
import { UserLink } from "./UserLink"

const usages: Record<TransactionUsage, string> = {
  order: msg("支付订单"),
  balance: msg("存入余额"),
  unclaimed: msg("用户已删除，待退款"),
}

export function OrderDetailModal({
  id,
  onOpen,
  onChange,
  onClose,
}: {
  id: number
  // 查看另一个订单
  onOpen: (id: number) => void
  onChange: () => void
  onClose: () => void
}) {
  const order = useQuery((signal) => ordersApi.get(id, signal), String(id))

  return (
    <Modal title={t("订单详情")} className="max-w-3xl" onClose={onClose}>
      <ModalBody>
        <QueryView query={order}>
          {(data) => (
            <Content
              order={data}
              onOpen={onOpen}
              onPaid={() => {
                order.reload()
                onChange()
              }}
            />
          )}
        </QueryView>
      </ModalBody>
    </Modal>
  )
}

function Content({
  order,
  onOpen,
  onPaid,
}: {
  order: OrderDetail
  onOpen: (id: number) => void
  onPaid: () => void
}) {
  return (
    <div className="grid gap-6 sm:grid-cols-2">
      <Section title={t("订单信息")}>
        <Details
          items={[
            [
              t("订单号"),
              <span className="font-mono text-xs">{order.order_no}</span>,
            ],
            [t("状态"), <OrderStatusBadge status={order.status} />],
            [
              t("用户", { context: "item" }),
              <UserLink id={order.user_id} email={order.email} />,
            ],
            [t("套餐", { context: "item" }), <bdi>{order.plan_name}</bdi>],
            [t("周期"), t(periodNames[order.period])],
            [t("类型"), t(orderTypeNames[order.type])],
            ...(order.payment_id === null
              ? []
              : [
                  [
                    t("支付方式", { context: "item" }),
                    <bdi>{order.payment_name || "—"}</bdi>,
                  ] as [string, ReactNode],
                ]),
            [t("创建时间"), <DateTimeText iso={order.created_at} />],
            [t("支付时间"), <OptionalTime iso={order.paid_at} />],
            [t("开通时间"), <OptionalTime iso={order.completed_at} />],
          ]}
        />
        {order.payment_id !== null && (
          <SyncButton id={order.id} onPaid={onPaid} />
        )}
        {order.status === "cancelled" && order.paid_at && (
          <p className="text-sm">
            {t("收款时原套餐的剩余价值已减少，订单取消，付款已存入用户余额。")}
          </p>
        )}
      </Section>
      <Section title={t("金额明细")}>
        <OrderAmountDetails order={order} />
      </Section>
      {(order.inviter_id !== null || order.commission_status) && (
        <Section title={t("佣金")}>
          <OrderCommission order={order} onChanged={onPaid} />
        </Section>
      )}
      {order.sources.length > 0 && (
        <Section title={t("折抵的订单")}>
          <ul className="grid gap-2">
            {order.sources.map((source) => (
              <li key={source.id}>
                <Button
                  variant="outline"
                  className="h-auto min-h-11 w-full compact:h-auto compact:min-h-9 justify-between gap-3 py-2 text-start whitespace-normal"
                  onClick={() => onOpen(source.id)}
                >
                  <span className="min-w-0 wrap-anywhere">
                    <bdi>{source.plan_name}</bdi> ·{" "}
                    {t(periodNames[source.period])}
                  </span>
                  <span className="shrink-0 tabular-nums">
                    {Money.format(source.value)}
                  </span>
                </Button>
              </li>
            ))}
          </ul>
        </Section>
      )}
      {order.transactions.length > 0 && (
        <Section title={t("收款记录")}>
          <ul className="grid gap-4">
            {order.transactions.map((item, index) => (
              <li key={index}>
                <Details
                  items={[
                    [t("金额"), Money.format(item.amount)],
                    [t("用途"), t(usages[item.usage])],
                    ...(item.usage === "order" && item.credited > 0
                      ? [
                          [
                            t("多付部分存入余额"),
                            Money.format(item.credited),
                          ] as [string, string],
                        ]
                      : []),
                    ...(item.payment_id === null
                      ? []
                      : [
                          [
                            t("支付方式", { context: "item" }),
                            <bdi>{item.payment_name || "—"}</bdi>,
                          ] as [string, ReactNode],
                        ]),
                    [
                      t("流水号"),
                      item.payment_id === null ? (
                        t("管理员标记")
                      ) : (
                        <span className="font-mono text-xs">
                          {item.transaction_no}
                        </span>
                      ),
                    ],
                    [t("时间"), <DateTimeText iso={item.created_at} />],
                  ]}
                />
              </li>
            ))}
          </ul>
        </Section>
      )}
    </div>
  )
}

// 没有收到回调时，向支付平台查询并补上收款
function SyncButton({ id, onPaid }: { id: number; onPaid: () => void }) {
  const { pending, error, run } = useAction()
  const [result, setResult] = useState<SyncResult>()

  async function sync() {
    setResult(undefined)
    const result = await ordersApi.syncPayment(id)
    setResult(result)
    if (result.received > 0) onPaid()
  }

  return (
    <>
      <FormError>{error}</FormError>
      <ul role="status" className="grid gap-1 text-sm empty:hidden">
        {result &&
          describeSync(result).map((line) => (
            <li key={line} className="wrap-anywhere">
              <bdi>{line}</bdi>
            </li>
          ))}
      </ul>
      <Button
        variant="outline"
        className="justify-self-start"
        disabled={pending}
        onClick={() => void run(sync)}
      >
        {pending ? t("查询中…") : t("查询付款结果")}
      </Button>
    </>
  )
}

function describeSync(result: SyncResult): string[] {
  const { checked, unsupported, failed, remaining, received, errors } = result
  return [
    ...(received > 0
      ? [t("支付平台已收款 {{amount}}", { amount: Money.format(received) })]
      : checked > 0
        ? [t("支付平台没有收到付款")]
        : []),
    // 已收款时只显示汇总
    ...(received > 0 ? [] : errors),
    ...(failed > 0
      ? [
          t("{{count}} 次支付查询失败，详见支付方式的异常记录", {
            count: failed,
          }),
        ]
      : []),
    ...(remaining > 0
      ? [t("还有 {{count}} 次支付没有查询，请稍后再试", { count: remaining })]
      : []),
    ...(unsupported > 0
      ? [t("{{count}} 次支付使用的平台不支持查询", { count: unsupported })]
      : []),
  ]
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="grid min-w-0 content-start gap-3">
      <h3 className="text-sm font-medium">{title}</h3>
      {children}
    </section>
  )
}

function OptionalTime({ iso }: { iso: string | null }) {
  return iso === null ? "—" : <DateTimeText iso={iso} />
}
