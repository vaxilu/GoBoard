import { resetMethodNames, type ResetMethod } from "./billing"
import { t } from "./i18n"
import { Traffic } from "./units"

export interface DescribedPlan {
  description: string
  traffic_limit: number
  speed_limit: number | null
  device_limit: number | null
  // system 只出现在管理端，表示使用系统设置
  reset_method: ResetMethod | "system"
}

export interface PlanFeature {
  feature: string
  support: boolean
}

// 套餐描述是 Markdown，或 [{"feature": "…", "support": true}] 形式的 JSON 列表
export class PlanDescription {
  static parse(plan: DescribedPlan): string | PlanFeature[] {
    const fill = (text: string) => PlanDescription.fill(text, plan)
    const list = PlanDescription.parseList(plan.description)
    return (
      list?.map(({ feature, support }) => ({
        feature: fill(feature),
        support,
      })) ?? fill(plan.description)
    )
  }

  private static parseList(text: string): PlanFeature[] | undefined {
    if (!text.trimStart().startsWith("[")) return undefined
    let list: unknown
    try {
      list = JSON.parse(text)
    } catch {
      return undefined
    }
    if (!Array.isArray(list)) return undefined
    const features: PlanFeature[] = []
    for (const item of list as unknown[]) {
      if (
        typeof item !== "object" ||
        item === null ||
        !("feature" in item) ||
        typeof item.feature !== "string"
      ) {
        return undefined
      }
      features.push({
        feature: item.feature,
        support: "support" in item && item.support === true,
      })
    }
    return features
  }

  private static fill(text: string, plan: DescribedPlan): string {
    const limit = (value: number | null) =>
      value === null ? t("不限") : String(value)
    const values: Record<string, () => string> = {
      transfer: () => Traffic.toGigabytes(plan.traffic_limit),
      speed: () => limit(plan.speed_limit),
      devices: () => limit(plan.device_limit),
      reset_method: () =>
        plan.reset_method === "system"
          ? t("使用系统设置")
          : t(resetMethodNames[plan.reset_method]),
    }
    return text.replace(
      /\{\{\s*(transfer|speed|devices|reset_method)\s*\}\}/g,
      (_, name: string) => values[name]!()
    )
  }
}
