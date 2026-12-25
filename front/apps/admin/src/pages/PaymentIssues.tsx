import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState, type ReactNode } from "react"

import {
  paymentsApi,
  type PaymentIssue,
  type PaymentIssueKind,
} from "../api/payments"
import { useListParams } from "../use-list-params"
import { OrderDetailModal } from "./OrderDetailModal"

const kinds: Record<PaymentIssueKind, string> = {
  signature: msg("签名不正确"),
  merchant: msg("商户号不符"),
  malformed: msg("回调内容不完整"),
  order: msg("找不到对应的支付"),
  currency: msg("币种不符"),
  amount: msg("金额不符"),
  uncredited: msg("收到的款项没有全部入账"),
  duplicate: msg("流水号与其他支付方式的收款重复，没有入账"),
  checkout: msg("发起支付失败"),
  query: msg("查询支付平台失败"),
}

export function PaymentIssues() {
  const { page, setPage } = useListParams()
  const [orderId, setOrderId] = useState<number>()
  const issues = useQuery(
    (signal) => paymentsApi.issues(page, signal),
    String(page),
  )

  return (
    <>
      <QueryView query={issues}>
        {({ items, total }) =>
          items.length === 0 ? (
            <EmptyState>{t("暂无异常记录")}</EmptyState>
          ) : (
            <>
              <ul
                aria-label={t("异常记录")}
                className="grid items-start gap-3 lg:grid-cols-2 2xl:grid-cols-3"
              >
                {items.map((issue) => (
                  <li key={issue.id} className="min-w-0">
                    <IssueCard issue={issue} onOpenOrder={setOrderId} />
                  </li>
                ))}
              </ul>
              <Pagination
                page={page}
                total={total}
                onChange={setPage}
              />
            </>
          )
        }
      </QueryView>
      {orderId !== undefined && (
        <OrderDetailModal
          id={orderId}
          onOpen={setOrderId}
          onChange={issues.reload}
          onClose={() => setOrderId(undefined)}
        />
      )}
    </>
  )
}

function IssueCard({
  issue,
  onOpenOrder,
}: {
  issue: PaymentIssue
  onOpenOrder: (id: number) => void
}) {
  const { kind, order_no, order_id, transaction_no, occurrences } = issue
  const mono = (text: string) => (
    <span className="font-mono text-xs">{text}</span>
  )
  const items: [string, ReactNode][] = [
    [t("支付方式", { context: "item" }), <bdi>{issue.payment_name}</bdi>],
    [
      t("订单号"),
      order_id === null ? (
        order_no && mono(order_no)
      ) : (
        <Button
          variant="link"
          className="-my-3 h-auto min-h-11 max-w-full px-0 text-end whitespace-normal underline compact:my-0 compact:h-auto compact:min-h-0 compact:px-0"
          onClick={() => onOpenOrder(order_id)}
        >
          {mono(order_no)}
        </Button>
      ),
    ],
    [t("流水号"), transaction_no && mono(transaction_no)],
    [t("应为"), issue.expected && <bdi>{issue.expected}</bdi>],
    [
      issue.expected ? t("收到") : t("详情"),
      issue.received && <bdi>{issue.received}</bdi>,
    ],
    [
      t("已入账"),
      (issue.credited_amount !== null ||
        kind === "uncredited" ||
        kind === "duplicate") &&
        Money.format(issue.credited_amount ?? 0),
    ],
    [t("来源 IP"), issue.ip],
    [t("次数"), occurrences > 1 && I18n.number(occurrences)],
    [t("最近发生"), <DateTimeText iso={issue.last_at} />],
  ]

  return (
    <Card>
      <CardContent className="grid gap-4">
        <h2 className="font-medium">{t(kinds[kind])}</h2>
        <Details items={items.filter(([, value]) => value)} />
      </CardContent>
    </Card>
  )
}
