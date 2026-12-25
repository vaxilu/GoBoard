import { t } from "../lib/i18n"
import { Money } from "../lib/money"
import { Traffic } from "../lib/units"

// 礼品卡的一份奖励，没有的项为 0。balance 单位分，traffic 单位字节
export interface GiftReward {
  balance: number
  traffic: number
  // 延长有效期的天数
  days: number
  devices: number
  // 清零已用流量
  reset_traffic: boolean
}

// 赠送的套餐，days 为 null 表示长期有效
export interface GiftPlan {
  name: string
  days: number | null
}

function rewardTexts(reward: GiftReward, plan?: GiftPlan): string[] {
  return [
    plan &&
      (plan.days === null
        ? t("套餐 {{name}}，长期有效", { name: plan.name })
        : t("套餐 {{name}}，有效期 {{count}} 天", {
            name: plan.name,
            count: plan.days,
          })),
    reward.balance > 0 &&
      t("余额 {{amount}}", { amount: Money.format(reward.balance) }),
    reward.traffic > 0 &&
      t("流量 {{amount}}，用完为止，套餐到期后失效", {
        amount: Traffic.format(reward.traffic),
      }),
    reward.days > 0 && t("有效期延长 {{count}} 天", { count: reward.days }),
    reward.devices > 0 &&
      t("设备数增加 {{count}} 台", { count: reward.devices }),
    reward.reset_traffic && t("清零已用流量"),
  ].filter((text) => typeof text === "string")
}

export function GiftRewardList({
  reward,
  plan,
}: {
  reward: GiftReward
  plan?: GiftPlan
}) {
  const texts = rewardTexts(reward, plan)
  if (texts.length === 0) return "—"
  return (
    <ul className="grid gap-1 wrap-anywhere">
      {texts.map((text) => (
        <li key={text}>{text}</li>
      ))}
    </ul>
  )
}
