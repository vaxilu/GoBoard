import type { GiftReward } from "@goboard/shared/components/gift-reward"
import type { ThemeColor } from "@goboard/shared/components/theme-provider"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

// 礼品卡的外观，为空表示没有
export interface GiftLook {
  icon_url: string
  background_url: string
  theme_color: "" | ThemeColor
}

export interface GiftOffer extends GiftLook {
  name: string
  description: string
  reward: GiftReward
  // 可能抽中的奖励，兑换时随机得到其中一项
  pool: GiftReward[]
  plan: {
    name: string
    traffic_limit: number
    speed_limit: number | null
    device_limit: number | null
    days: number | null
  } | null
  // 已计入各项奖励的节日比例，100 表示没有
  bonus_percent: number
}

// 实际得到的奖励，plan_name 为空表示没有赠送套餐
interface Redeemed {
  name: string
  reward: GiftReward
  plan_name: string
  plan_days: number | null
}

export type GiftResult = Redeemed & GiftLook

export interface GiftRecord extends Redeemed {
  id: number
  // 兑换码的最后 4 位
  code_suffix: string
  created_at: string
}

export const giftCardsApi = {
  check: (code: string) =>
    client.post<GiftOffer>("/gift-cards/check", { code }),

  redeem: (code: string) =>
    client.post<GiftResult>("/gift-cards/redeem", { code }),

  history: (page: Paging, signal: AbortSignal) =>
    client.get<{ items: GiftRecord[]; total: number }>(
      ApiClient.withQuery("/gift-cards/history", {
        ...page,
      }),
      signal
    ),
}
