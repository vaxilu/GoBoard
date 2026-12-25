import { msg } from "./i18n"

export type Period =
  | "monthly"
  | "quarterly"
  | "half_yearly"
  | "yearly"
  | "two_yearly"
  | "three_yearly"
  | "onetime"
  | "reset_traffic"

export const periodNames: Record<Period, string> = {
  monthly: msg("月付"),
  quarterly: msg("季付"),
  half_yearly: msg("半年付"),
  yearly: msg("年付"),
  two_yearly: msg("两年付"),
  three_yearly: msg("三年付"),
  onetime: msg("一次性"),
  reset_traffic: msg("流量重置包"),
}

// 按显示顺序排列
export const periods = Object.keys(periodNames) as Period[]

// 单位分，没有的周期不出售
export type Prices = Partial<Record<Period, number>>

// 实际生效的流量重置方式
export type ResetMethod =
  | "never"
  | "monthly_first"
  | "monthly_anniversary"
  | "yearly_first"
  | "yearly_anniversary"

export const resetMethodNames: Record<ResetMethod, string> = {
  never: msg("不重置"),
  monthly_first: msg("每月 1 日"),
  monthly_anniversary: msg("每月到期日"),
  yearly_first: msg("每年 1 月 1 日"),
  yearly_anniversary: msg("每年到期日"),
}

export type OrderType = "new" | "renewal" | "change" | "reset_traffic"

export const orderTypeNames: Record<OrderType, string> = {
  new: msg("新购"),
  renewal: msg("续费"),
  change: msg("更换套餐"),
  reset_traffic: msg("流量重置包"),
}

export type OrderStatus =
  "pending" | "processing" | "completed" | "cancelled" | "surplused"

// 订单的金额明细，单位分
export interface OrderAmounts {
  price: number
  coupon_discount: number
  user_discount: number
  // 旧套餐的剩余价值，其中 surplus_credit 超出应付金额，开通时存入余额
  surplus_amount: number
  surplus_credit: number
  balance_amount: number
  // 仍需在线支付的金额，不含手续费
  total_amount: number
  handling_amount?: number
}
