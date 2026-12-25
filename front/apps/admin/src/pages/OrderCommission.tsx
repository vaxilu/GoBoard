import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState, type ComponentProps } from "react"

import {
  commissionStatuses,
  ordersApi,
  type CommissionStatus,
  type OrderDetail,
} from "../api/orders"
import { settingsApi } from "../api/settings"

// 订单详情中的佣金：状态、各级所得，以及发放、作废和恢复
export function OrderCommission({
  order,
  onChanged,
}: {
  order: OrderDetail
  onChanged: () => void
}) {
  const [target, setTarget] = useState<CommissionStatus>()
  const { commission_status: status } = order
  const completed = order.status === "completed" || order.status === "surplused"

  return (
    <>
      <Details
        items={[
          [t("邀请人"), <bdi>{order.inviter_email ?? t("用户已删除")}</bdi>],
          [t("佣金"), Money.format(order.commission_amount)],
          ...(status
            ? [
                [t("佣金状态"), t(commissionStatuses[status])] as [
                  string,
                  string,
                ],
              ]
            : []),
        ]}
      />
      {order.commissions.length > 0 && (
        <ul className="grid gap-2 border-t pt-3 text-sm">
          {order.commissions.map((item) => (
            <li key={item.level} className="grid gap-1">
              <span className="flex justify-between gap-4">
                <span>{t("第 {{level}} 级", { level: item.level })}</span>
                <span className="tabular-nums">
                  {Money.format(item.amount)}
                </span>
              </span>
              <span className="flex flex-wrap justify-between gap-x-4 text-muted-foreground">
                <bdi className="min-w-0 wrap-anywhere">
                  {item.email ?? t("用户已删除")}
                </bdi>
                <DateTimeText iso={item.created_at} />
              </span>
            </li>
          ))}
        </ul>
      )}
      <div className="flex flex-wrap gap-2 empty:hidden">
        {status === "pending" && completed && (
          <Button variant="outline" onClick={() => setTarget("paid")}>
            {t("立即发放佣金")}
          </Button>
        )}
        {status === "pending" && (
          <Button variant="outline" onClick={() => setTarget("invalid")}>
            {t("作废佣金")}
          </Button>
        )}
        {status === "invalid" && order.status !== "cancelled" && (
          <Button variant="outline" onClick={() => setTarget("pending")}>
            {t("恢复佣金")}
          </Button>
        )}
      </div>
      {target && (
        <CommissionDialog
          target={target}
          onClose={() => setTarget(undefined)}
          onConfirm={async () => {
            await ordersApi.setCommission(order.id, target)
            setTarget(undefined)
            onChanged()
          }}
        />
      )}
    </>
  )
}

type DialogActions = Pick<
  ComponentProps<typeof ConfirmDialog>,
  "onClose" | "onConfirm"
>

function CommissionDialog({
  target,
  ...actions
}: DialogActions & { target: CommissionStatus }) {
  switch (target) {
    case "paid":
      return (
        <ConfirmDialog
          title={t("立即发放佣金？")}
          description={t("发放后不能撤回。")}
          confirmLabel={t("发放")}
          {...actions}
        />
      )
    case "invalid":
      return (
        <ConfirmDialog
          title={t("作废佣金？")}
          description={t("作废后不再发放，之后仍可恢复。")}
          confirmLabel={t("作废")}
          {...actions}
        />
      )
    case "pending":
      return <RestoreDialog {...actions} />
    default:
      return target satisfies never
  }
}

function RestoreDialog(actions: DialogActions) {
  const { data: settings } = useQuery((signal) => settingsApi.get(signal))
  return (
    <ConfirmDialog
      title={t("恢复佣金？")}
      description={
        !settings
          ? t("恢复后为待确认。")
          : settings.invite.commission_auto_confirm
            ? t("恢复后为待确认，确认期满后自动发放。")
            : t("恢复后为待确认，需要手动发放。")
      }
      confirmLabel={t("恢复")}
      {...actions}
    />
  )
}
