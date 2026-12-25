import {
  GiftRewardList,
  type GiftReward,
} from "@goboard/shared/components/gift-reward"
import { t } from "@goboard/shared/lib/i18n"

// 模板或兑换码的奖励，random 是另外随机获得一项时的项数
export function GiftRewards({
  reward,
  plan_name,
  plan_days,
  random,
}: {
  reward: GiftReward
  // 为空表示没有赠送套餐
  plan_name: string
  plan_days: number | null
  random: number
}) {
  const fixed = plan_name !== "" || Object.values(reward).some(Boolean)
  return (
    <>
      {(fixed || random === 0) && (
        <GiftRewardList
          reward={reward}
          plan={plan_name ? { name: plan_name, days: plan_days } : undefined}
        />
      )}
      {random > 0 && (
        <p className="not-first:mt-1">
          {t("随机奖励 {{count}} 项", { count: random })}
        </p>
      )}
    </>
  )
}
