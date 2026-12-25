import type { DateRange } from "@goboard/shared/components/date-range-field"
import type { GiftReward } from "@goboard/shared/components/gift-reward"
import type { ThemeColor } from "@goboard/shared/components/theme-provider"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type GiftType = "general" | "plan" | "mystery"

export interface GiftPoolItem extends GiftReward {
  weight: number
}

// 数值为 null、套餐为空时不限
export interface GiftRules {
  new_user_days: number | null
  paid_users_only: boolean
  invited_only: boolean
  plan_ids: number[]
  excluded_plan_ids: number[]
  max_per_user: number | null
  cooldown_hours: number | null
  // 邀请人得到的余额与流量占兑换者的百分比
  inviter_percent: number
  // 节日期间的奖励比例，200 即两倍
  bonus_percent: number | null
  bonus_from: string | null
  bonus_to: string | null
}

export interface GiftTemplateInput {
  name: string
  description: string
  type: GiftType
  enabled: boolean
  plan_id: number | null
  // null 表示长期有效
  plan_days: number | null
  reward: GiftReward
  pool: GiftPoolItem[]
  rules: GiftRules
  // 较小的在前
  sort: number
  // 兑换时显示的图标、背景图和主题色，为空时不显示或跟随站点
  icon_url: string
  background_url: string
  theme_color: "" | Exclude<ThemeColor, "default">
}

export interface GiftTemplate extends GiftTemplateInput {
  id: number
  plan_name: string
  // 已生成的兑换码数与兑换次数
  codes: number
  usages: number
  created_at: string
}

export type GiftTemplateFilter = Record<"q" | "type" | "enabled", string>

// 用于选择和筛选，包含全部模板
export type GiftTemplateOption = Pick<GiftTemplate, "id" | "name" | "enabled">

export type GiftCodeStatus = "available" | "used" | "expired" | "disabled"

export interface GiftCodeInput {
  enabled: boolean
  // 可供多少人使用
  max_uses: number
  expires_at: string | null
}

export interface GiftCode extends GiftCodeInput {
  id: number
  code: string
  template_id: number
  template_name: string
  type: GiftType
  // 可以得到的奖励，仅供一人使用的兑换码使用后为实际得到的奖励
  reward: GiftReward
  // 为空表示没有赠送套餐
  plan_name: string
  plan_days: number | null
  // 其中随机奖励的项数
  random: number
  batch_id: number
  status: GiftCodeStatus
  used_count: number
  // 没有使用过时为 null
  last_used_at: string | null
  // 最近的使用者，用户删除后为 null
  last_user_id: number | null
  last_user_email: string | null
  created_at: string
}

export interface GenerateGiftCodes {
  request_id: string
  template_id: number
  count: number
  // 加在兑换码前面
  prefix: string
  max_uses: number
  expires_at: string | null
}

export type GiftCodeFilter = Record<
  "q" | "template_id" | "batch_id" | "status",
  string
>

export interface GiftUsage {
  id: number
  code: string
  template_name: string
  // 用户删除后为 null
  user_id: number | null
  email: string | null
  reward: GiftReward
  // 为空表示没有赠送套餐
  plan_name: string
  plan_days: number | null
  bonus_percent: number
  // null 表示没有奖励邀请人，或邀请人已删除
  inviter_id: number | null
  inviter_email: string | null
  inviter_reward: GiftReward
  created_at: string
}

export interface GiftStats {
  templates: number
  enabled_templates: number
  codes: number
  used_codes: number
  usages: number
  // 服务器的日期
  today: string
  // 所选范围内的每一天
  daily: { date: string; count: number }[]
}

const templates = "/gift-cards/templates"

export const giftTemplatesApi = {
  list: (page: Paging, filter: GiftTemplateFilter, signal: AbortSignal) =>
    client.get<Page<GiftTemplate>>(
      ApiClient.withQuery(templates, { ...filter, ...page }),
      signal
    ),

  options: (signal: AbortSignal) =>
    client.get<GiftTemplateOption[]>(`${templates}/options`, signal),

  create: (input: GiftTemplateInput) => client.post(templates, input),

  update: (id: number, input: GiftTemplateInput) =>
    client.put(`${templates}/${id}`, input),

  setEnabled: async (id: number, enabled: boolean): Promise<void> => {
    await client.put(`${templates}/${id}/enabled`, { enabled })
  },

  delete: (id: number) => client.delete(`${templates}/${id}`),
}

const codes = "/gift-cards/codes"

export const giftCodesApi = {
  list: (page: Paging, filter: GiftCodeFilter, signal: AbortSignal) =>
    client.get<Page<GiftCode>>(
      ApiClient.withQuery(codes, { ...filter, ...page }),
      signal
    ),

  generate: (input: GenerateGiftCodes) =>
    client.post<{ batch_id: number }>(codes, input),

  export: (filter: GiftCodeFilter) =>
    client.download(
      ApiClient.withQuery(`${codes}/export`, { ...filter }),
      "gift-cards.csv"
    ),

  update: (id: number, input: GiftCodeInput) =>
    client.put(`${codes}/${id}`, input),

  setEnabled: (id: number, enabled: boolean) =>
    client.put(`${codes}/${id}/enabled`, { enabled }),

  delete: (id: number) => client.delete(`${codes}/${id}`),
}

export const giftUsagesApi = {
  list: (
    page: Paging,
    filter: Record<"q" | "template_id", string>,
    signal: AbortSignal
  ) =>
    client.get<Page<GiftUsage>>(
      ApiClient.withQuery("/gift-cards/usages", {
        ...filter,
        ...page,
      }),
      signal
    ),

  stats: (range: DateRange, signal: AbortSignal) =>
    client.get<GiftStats>(
      ApiClient.withQuery("/gift-cards/stats", { ...range }),
      signal
    ),
}
