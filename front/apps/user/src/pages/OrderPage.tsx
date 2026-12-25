import { Button, buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import {
  OrderAmountDetails,
  OrderStatusBadge,
} from "@goboard/shared/components/order"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { orderTypeNames, periodNames } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Limit, Traffic } from "@goboard/shared/lib/units"
import { useEffect, useEffectEvent, useState, type ReactNode } from "react"
import { Link, useParams } from "react-router"

import { ordersApi, type OrderDetail } from "../api/orders"
import { PaymentCard } from "./PaymentCard"

const POLL_INTERVAL = 3000
// 下单后这段时间内，已取消的订单仍可能收到付款
const LATE_PAYMENT_TIME = 24 * 60 * 60 * 1000

export function OrderPage() {
  const { no = "" } = useParams()
  const order = useQuery((signal) => ordersApi.get(no, signal), no)
  useStatusPolling(order.data, order.reload)

  return (
    <>
      <PageHeader title={t("订单详情")}>
        <Link to="/orders" className={buttonVariants({ variant: "outline" })}>
          {t("全部订单")}
        </Link>
      </PageHeader>
      <QueryView query={order}>
        {(data) => (
          <div className="grid items-start gap-4 md:grid-cols-2">
            <div className="grid min-w-0 gap-4">
              <StatusCard order={data} onChange={order.reload} />
              {data.status === "pending" && (
                // 收到款项后重新挂载，关闭二维码弹窗
                <PaymentCard key={data.transactions.length} order={data} />
              )}
              <AmountCard order={data} />
            </div>
            <div className="grid min-w-0 gap-4">
              <InfoCard order={data} />
              {data.transactions.length > 0 && <TransactionCard order={data} />}
            </div>
          </div>
        )}
      </QueryView>
    </>
  )
}

// 等待支付或开通时定时查询，状态变化或收到款项后重新加载
function useStatusPolling(order: OrderDetail | undefined, reload: () => void) {
  // 取消前打开的付款页面仍可能付款
  const waiting =
    order?.status === "pending" ||
    order?.status === "processing" ||
    (order?.status === "cancelled" && order.payment_name !== "")
  const check = useEffectEvent(async (signal: AbortSignal) => {
    if (!order || document.hidden) return
    const age = Date.now() - Date.parse(order.created_at)
    if (order.status === "cancelled" && age > LATE_PAYMENT_TIME) return
    try {
      const latest = await ordersApi.status(order.order_no, signal)
      if (signal.aborted) return
      const received = order.transactions.reduce(
        (sum, { amount }) => sum + amount,
        0,
      )
      if (
        latest.status !== order.status ||
        latest.received_amount !== received
      ) {
        reload()
      }
    } catch {
      // 网络中断时等下一次查询
    }
  })

  useEffect(() => {
    if (!waiting) return
    const controller = new AbortController()
    const timer = setInterval(
      () => void check(controller.signal),
      POLL_INTERVAL,
    )
    return () => {
      clearInterval(timer)
      controller.abort()
    }
  }, [waiting, order?.order_no])
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{title}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">{children}</CardContent>
    </Card>
  )
}

function StatusCard({
  order,
  onChange,
}: {
  order: OrderDetail
  onChange: () => void
}) {
  const [cancelling, setCancelling] = useState(false)

  return (
    <Section title={t("订单状态")}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <OrderStatusBadge status={order.status} />
        <StatusAction order={order} onCancel={() => setCancelling(true)} />
      </div>
      <StatusHint order={order} />
      {order.expires_at && <Countdown until={order.expires_at} />}
      {cancelling && (
        <ConfirmDialog
          title={t("取消订单？")}
          description={
            order.balance_amount > 0
              ? t("取消后，抵扣的余额将退回账户。")
              : t("取消后需要重新下单。")
          }
          confirmLabel={t("取消订单")}
          onConfirm={async () => {
            await ordersApi.cancel(order.order_no)
            setCancelling(false)
            onChange()
          }}
          onClose={() => setCancelling(false)}
        />
      )}
    </Section>
  )
}

function StatusHint({ order }: { order: OrderDetail }) {
  if (order.transactions.length === 0) return null
  switch (order.status) {
    case "pending":
      return <p>{t("付款金额不足，已存入余额。取消后重新下单可使用余额。")}</p>
    case "cancelled":
      return (
        <p>
          {/* 收款后仍被取消，是因为等待支付期间原套餐的折抵减少 */}
          {order.paid_at
            ? t("原套餐的剩余价值已减少，已支付的金额存入余额，请重新下单。")
            : t("订单已取消，收到的付款已存入余额。")}
        </p>
      )
    case "processing":
    case "completed":
    case "surplused":
      return null
    default:
      return order.status satisfies never
  }
}

function StatusAction({
  order,
  onCancel,
}: {
  order: OrderDetail
  onCancel: () => void
}) {
  switch (order.status) {
    case "pending":
      return (
        <Button variant="destructive" onClick={onCancel}>
          {t("取消订单")}
        </Button>
      )
    case "completed":
      return (
        <Link to="/" className={buttonVariants()}>
          {t("查看订阅")}
        </Link>
      )
    case "cancelled":
      return (
        <Link to={`/plans/${order.plan_id}`} className={buttonVariants()}>
          {t("重新下单")}
        </Link>
      )
    case "processing":
    case "surplused":
      return null
    default:
      return order.status satisfies never
  }
}

function Countdown({ until }: { until: string }) {
  const [now, setNow] = useState(Date.now)

  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [])

  const seconds = Math.max(0, Math.ceil((Date.parse(until) - now) / 1000))
  const parts = [seconds / 3600, (seconds % 3600) / 60, seconds % 60]
  return (
    <Details
      items={[
        [
          t("剩余支付时间"),
          <span role="timer" dir="ltr" className="font-medium tabular-nums">
            {parts
              .map((part) => String(Math.floor(part)).padStart(2, "0"))
              .join(":")}
          </span>,
        ],
      ]}
    />
  )
}

function InfoCard({ order }: { order: OrderDetail }) {
  const times: [string, string | null][] = [
    [t("下单时间"), order.created_at],
    [t("支付时间"), order.paid_at],
    [t("开通时间"), order.completed_at],
  ]

  return (
    <Section title={t("订单信息")}>
      <Details
        items={[
          [
            t("订单号"),
            <span className="font-mono text-xs">{order.order_no}</span>,
          ],
          [t("套餐"), <bdi>{order.plan_name}</bdi>],
          [t("周期"), t(periodNames[order.period])],
          [t("类型"), t(orderTypeNames[order.type])],
          [t("流量"), Traffic.format(order.traffic_limit)],
          [t("限速"), Limit.speed(order.speed_limit)],
          [t("设备数"), Limit.devices(order.device_limit)],
          ...(order.status !== "pending" && order.payment_name
            ? [
                [t("支付方式"), <bdi>{order.payment_name}</bdi>] as [
                  string,
                  ReactNode,
                ],
              ]
            : []),
          ...times
            .filter(([, iso]) => iso !== null)
            .map(([label, iso]): [string, ReactNode] => [
              label,
              <DateTimeText iso={iso!} />,
            ]),
        ]}
      />
    </Section>
  )
}

function AmountCard({ order }: { order: OrderDetail }) {
  // 待支付时手续费随所选的支付方式变化，与应付总额一起在 PaymentCard 中显示
  const pending = order.status === "pending"
  const handling = pending ? 0 : order.handling_amount
  return (
    <Section title={t("金额明细")}>
      <OrderAmountDetails
        order={{ ...order, handling_amount: handling }}
        subtotal={pending}
      />
      {order.sources.length > 0 && (
        <div className="grid gap-1">
          <h3 className="text-muted-foreground">{t("折抵的订单")}</h3>
          <ul>
            {order.sources.map((source) => (
              <li key={source.order_no}>
                <Link
                  to={`/orders/${source.order_no}`}
                  className="flex min-h-11 items-center text-primary underline-offset-4 wrap-anywhere hover:underline"
                >
                  <span className="min-w-0">
                    <bdi>{source.plan_name}</bdi> ·{" "}
                    {t(periodNames[source.period])}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Section>
  )
}

function TransactionCard({ order }: { order: OrderDetail }) {
  return (
    <Section title={t("付款记录")}>
      <ul className="grid gap-4">
        {order.transactions.map((item, index) => (
          <li key={index}>
            <Details
              items={[
                [t("付款金额"), Money.format(item.amount)],
                ...(item.credited > 0
                  ? [
                      [t("存入余额"), Money.format(item.credited)] as [
                        string,
                        string,
                      ],
                    ]
                  : []),
                [t("付款时间"), <DateTimeText iso={item.created_at} />],
              ]}
            />
          </li>
        ))}
      </ul>
    </Section>
  )
}
