import { Details } from "@goboard/shared/components/page"
import { PlanDescriptionView } from "@goboard/shared/components/plan-description"
import { Badge } from "@goboard/shared/components/status-badge"
import { resetMethodNames } from "@goboard/shared/lib/billing"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Limit, Traffic } from "@goboard/shared/lib/units"

import type { Availability, Plan } from "./api/plans"

export const unavailableReasons: Record<
  Exclude<Availability, "available">,
  string
> = {
  sold_out: msg("已售罄"),
  not_for_sale: msg("已停售"),
  not_renewable: msg("不支持续费"),
  change_disabled: msg("到期前不能更换"),
}

// 套餐的标签、额度与描述，套餐列表与下单页共用
export function PlanInfo({ plan }: { plan: Plan }) {
  return (
    <div className="grid gap-4">
      {(plan.current || plan.tags.length > 0) && (
        <ul className="flex flex-wrap gap-1.5">
          {plan.current && (
            <li>
              <Badge tone="primary">{t("当前套餐")}</Badge>
            </li>
          )}
          {plan.tags.map((tag) => (
            <li
              key={tag}
              className="max-w-full rounded-full bg-muted px-2 py-0.5 text-xs font-medium wrap-anywhere"
            >
              <bdi>{tag}</bdi>
            </li>
          ))}
        </ul>
      )}
      <Details
        items={[
          [t("流量"), Traffic.format(plan.traffic_limit)],
          [t("限速"), Limit.speed(plan.speed_limit)],
          [t("设备数"), Limit.devices(plan.device_limit)],
          [t("流量重置"), t(resetMethodNames[plan.reset_method])],
          ...(plan.remaining === null
            ? []
            : [
                [t("剩余名额"), I18n.number(plan.remaining)] as [
                  string,
                  string,
                ],
              ]),
        ]}
      />
      <PlanDescriptionView plan={plan} />
    </div>
  )
}
