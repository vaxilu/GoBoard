import type {
  OrderType,
  Period,
  Prices,
  ResetMethod,
} from "@goboard/shared/lib/billing"
import type { DescribedPlan } from "@goboard/shared/lib/plan-description"

import { client } from "./client"

// 能否购买周期，不涉及流量重置包
export type Availability =
  | "available"
  | "sold_out"
  | "not_for_sale"
  // 使用中的套餐不支持续费
  | "not_renewable"
  // 当前套餐到期前不能更换
  | "change_disabled"

export interface Plan extends DescribedPlan {
  id: number
  name: string
  reset_method: ResetMethod
  prices: Prices
  tags: string[]
  // 剩余名额，null 表示不限
  remaining: number | null
  availability: Availability
  current: boolean
  // 可以购买流量重置包
  resettable: boolean
  // 购买各周期时的订单类型
  order_types: Partial<Record<Period, OrderType>>
}

export const plansApi = {
  list: (signal: AbortSignal) => client.get<Plan[]>("/plans", signal),

  get: (id: number, signal: AbortSignal) =>
    client.get<Plan>(`/plans/${id}`, signal),
}
