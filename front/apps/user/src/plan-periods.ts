import { periods, type Period } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"

import type { Plan } from "./api/plans"

// 套餐出售的周期，按显示顺序排列
export class PlanPeriods {
  static recurring(this: void, { prices }: Plan): Period[] {
    return periods.filter(
      (period) =>
        period !== "onetime" &&
        period !== "reset_traffic" &&
        prices[period] !== undefined
    )
  }

  // 不含流量重置包
  static subscription(this: void, { prices }: Plan): Period[] {
    return periods.filter(
      (period) => period !== "reset_traffic" && prices[period] !== undefined
    )
  }

  // 购买该周期的按钮文字，name 为可访问名称
  static action(plan: Plan, period: Period): { text: string; name: string } {
    const name = { name: plan.name }
    if (plan.order_types[period] === "change") {
      return { text: t("更换"), name: t("更换为 {{name}}", name) }
    }
    return plan.current
      ? { text: t("续费"), name: t("续费 {{name}}", name) }
      : { text: t("购买"), name: t("购买 {{name}}", name) }
  }

  // 当前用户可以下单的周期
  static orderable(plan: Plan): Period[] {
    return [
      ...(plan.availability === "available"
        ? PlanPeriods.subscription(plan)
        : []),
      ...(plan.resettable ? (["reset_traffic"] as const) : []),
    ]
  }
}
