import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Tabs } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState } from "react"

import { paymentsApi, type Gateway, type Payment } from "../api/payments"
import { PaymentForm } from "./PaymentForm"
import { PaymentIssues } from "./PaymentIssues"
import { VisibleSwitch } from "./VisibleSwitch"

type PaymentDialog =
  { kind: "create" } | { kind: "edit" | "delete"; payment: Payment }

export function PaymentsPage() {
  return (
    <>
      <PageHeader title={t("支付方式")} />
      <Tabs
        label={t("支付方式")}
        tabs={[
          {
            value: "methods",
            label: t("支付方式"),
            content: () => <PaymentList />,
          },
          {
            value: "issues",
            label: t("异常记录"),
            content: () => <PaymentIssues />,
          },
        ]}
      />
    </>
  )
}

function PaymentList() {
  const query = useQuery(async (signal) => {
    const [payments, gateways] = await Promise.all([
      paymentsApi.list(signal),
      paymentsApi.gateways(signal),
    ])
    return { payments, gateways }
  })
  const [dialog, setDialog] = useState<PaymentDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  return (
    <QueryView query={query}>
      {({ payments, gateways }) => (
        <>
          <Button
            className="mb-4"
            onClick={() => setDialog({ kind: "create" })}
          >
            {t("新建支付方式")}
          </Button>
          {payments.length > 0 && (
            <p className="mb-4 text-sm text-muted-foreground">
              {t("请在防火墙和 CDN 中放行回调地址。")}
            </p>
          )}
          <DataList
            label={t("支付方式")}
            rows={payments}
            rowKey={(payment) => payment.id}
            empty={t("暂无支付方式")}
            onReorder={async (ids) => {
              await paymentsApi.sort(ids)
              query.reload()
            }}
            columns={[
              { header: t("名称"), cell: (payment) => payment.name },
              { header: "ID", cell: (payment) => payment.id },
              {
                header: t("启用"),
                cell: (payment) => (
                  <VisibleSwitch
                    name={payment.name}
                    label={t("启用 {{name}}", { name: payment.name })}
                    visible={payment.enabled}
                    onChange={async (enabled) => {
                      await paymentsApi.setEnabled(payment.id, enabled)
                      query.reload()
                    }}
                  />
                ),
              },
              {
                header: t("支付平台"),
                cell: ({ gateway }) =>
                  gateways.find(({ code }) => code === gateway)?.name,
              },
              { header: t("手续费"), cell: formatFee },
              {
                header: t("回调地址"),
                long: true,
                cell: ({ name, notify_url }) => (
                  <span className="flex min-w-0 items-center gap-1 in-[dd]:justify-end">
                    <span className="min-w-0 font-mono text-xs break-all">
                      {notify_url}
                    </span>
                    <CopyButton
                      iconOnly
                      text={notify_url}
                      label={t("复制 {{name}} 的回调地址", { name })}
                    />
                  </span>
                ),
              },
            ]}
            actions={(payment) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: payment.name })}
                  onClick={() => setDialog({ kind: "edit", payment })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  aria-label={t("删除 {{name}}", { name: payment.name })}
                  onClick={() => setDialog({ kind: "delete", payment })}
                >
                  {t("删除")}
                </Button>
              </>
            )}
          />
          {dialog && (
            <PaymentDialogs
              dialog={dialog}
              gateways={gateways}
              onDone={done}
              onClose={close}
            />
          )}
        </>
      )}
    </QueryView>
  )
}

function formatFee({ fee_fixed, fee_rate }: Payment): string {
  const parts = [
    ...(fee_fixed > 0 ? [Money.format(fee_fixed)] : []),
    ...(fee_rate > 0 ? [I18n.percent(fee_rate / 10_000, 2)] : []),
  ]
  return parts.join(" + ") || "—"
}

function PaymentDialogs({
  dialog,
  gateways,
  onDone,
  onClose,
}: {
  dialog: PaymentDialog
  gateways: Gateway[]
  onDone: () => void
  onClose: () => void
}) {
  switch (dialog.kind) {
    case "create":
      return (
        <PaymentForm gateways={gateways} onDone={onDone} onClose={onClose} />
      )
    case "edit":
      return (
        <PaymentForm
          payment={dialog.payment}
          gateways={gateways}
          onDone={onDone}
          onClose={onClose}
        />
      )
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除支付方式“{{name}}”？", { name: dialog.payment.name })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onConfirm={async () => {
            await paymentsApi.delete(dialog.payment.id)
            onDone()
          }}
          onClose={onClose}
        />
      )
    default:
      return dialog satisfies never
  }
}
