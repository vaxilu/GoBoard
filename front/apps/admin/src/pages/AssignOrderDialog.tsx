import { FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MoneyField,
  SelectField,
} from "@goboard/shared/components/fields"
import {
  periodNames,
  periods,
  type Period,
} from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { ordersApi } from "../api/orders"
import type { Plan } from "../api/plans"

export function AssignOrderDialog({
  email,
  plans,
  onDone,
  onClose,
}: {
  email?: string
  plans: Plan[]
  onDone: () => void
  onClose: () => void
}) {
  const [planId, setPlanId] = useState("")
  const [period, setPeriod] = useState<Period>("monthly")
  const plan = plans.find(({ id }) => String(id) === planId)

  return (
    <FormModal
      title={t("分配订单")}
      submitLabel={t("分配")}
      onClose={onClose}
      onSubmit={async (values) => {
        await ordersApi.assign({
          email: values.text("email"),
          plan_id: Number(planId),
          period,
          total_amount: values.cents("total_amount") ?? 0,
        })
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("用户邮箱")}
        name="email"
        type="email"
        autoComplete="off"
        maxLength={254}
        defaultValue={email}
        required
      />
      <SelectField
        label={t("套餐", { context: "item" })}
        value={planId}
        required
        onChange={(event) => setPlanId(event.target.value)}
      >
        <option value="" disabled>
          {t("请选择")}
        </option>
        {plans.map((plan) => (
          <option key={plan.id} value={plan.id}>
            {plan.name}
          </option>
        ))}
      </SelectField>
      <SelectField
        label={t("周期")}
        value={period}
        onChange={(event) => setPeriod(event.target.value as Period)}
      >
        {periods.map((period) => (
          <option key={period} value={period}>
            {t(periodNames[period])}
          </option>
        ))}
      </SelectField>
      <MoneyField
        // 换套餐或周期后带出对应的价格
        key={`${planId} ${period}`}
        label={t("支付金额")}
        name="total_amount"
        defaultCents={plan?.prices[period]}
        required
      />
    </FormModal>
  )
}
