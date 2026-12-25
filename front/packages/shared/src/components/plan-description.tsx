import { Check, X } from "lucide-react"

import { t } from "../lib/i18n"
import { PlanDescription, type DescribedPlan } from "../lib/plan-description"
import { Markdown } from "./markdown"

// 替换变量后的套餐描述
export function PlanDescriptionView({ plan }: { plan: DescribedPlan }) {
  const content = PlanDescription.parse(plan)
  if (typeof content === "string") {
    return content.trim() && <Markdown>{content}</Markdown>
  }
  return (
    <ul className="grid gap-2">
      {content.map(({ feature, support }, index) => (
        <li
          key={index}
          className={
            support ? "flex gap-2" : "flex gap-2 text-muted-foreground"
          }
        >
          {support ? (
            <Check
              className="mt-0.5 size-4 shrink-0 text-primary"
              aria-label={t("支持")}
            />
          ) : (
            <X className="mt-0.5 size-4 shrink-0" aria-label={t("不支持")} />
          )}
          <bdi className="min-w-0 wrap-anywhere">{feature}</bdi>
        </li>
      ))}
    </ul>
  )
}
