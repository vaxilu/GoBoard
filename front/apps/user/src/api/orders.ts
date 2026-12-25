import { ApiClient } from "@goboard/shared/lib/api-client"
import type {
  OrderAmounts,
  OrderStatus,
  OrderType,
  Period,
} from "@goboard/shared/lib/billing"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface Order extends Required<OrderAmounts> {
  order_no: string
  type: OrderType
  period: Period
  status: OrderStatus
  plan_id: number
  plan_name: string
  created_at: string
  // 自动取消的时间，只有待支付的订单有
  expires_at: string | null
  paid_at: string | null
  completed_at: string | null
}

export interface OrderDetail extends Order {
  traffic_limit: number
  speed_limit: number | null
  device_limit: number | null
  // 参与折抵的旧订单
  sources: Pick<Order, "order_no" | "plan_name" | "period">[]
  transactions: Transaction[]
  // 最近一次发起支付使用的支付方式，没有发起过时为空
  payment_name: string
}

// 一笔到账的付款，credited 是其中存入余额的金额
export interface Transaction {
  amount: number
  credited: number
  created_at: string
}

// 可以用于某个订单的支付方式，payable 为含手续费的应付金额
export interface PaymentOffer {
  id: number
  name: string
  icon_url: string
  handling_amount: number
  payable: number
  // 以结算货币计的金额和货币代码，与站点货币相同时为空
  charge: string
  currency: string
}

export interface Checkout {
  kind: "redirect" | "qrcode"
  // 跳转地址或二维码内容
  target: string
}

export interface OrderPreview extends OrderAmounts {
  type: OrderType
  // 立即开通后的到期时间，null 表示长期有效
  expired_at: string | null
  // 开通时清零已用流量
  clears_traffic: boolean
  // 下单前的余额
  account_balance: number
}

export interface NewOrder {
  plan_id: number
  period: Period
  // 为空时不使用优惠券
  coupon_code: string
  // 用户确认的金额，与下单时不符则返回 quote_changed
  expected: Pick<
    OrderPreview,
    "type" | "price" | "coupon_discount" | "user_discount" | "surplus_amount"
  >
  // 重复提交时返回已有的订单
  idempotency_key: string
}

export const ordersApi = {
  list: (page: Paging, status: string, signal: AbortSignal) =>
    client.get<{ items: Order[]; total: number }>(
      ApiClient.withQuery("/orders", { ...page, status }),
      signal
    ),

  // 每个用户最多一个未完成的订单，且总是最新的一个
  unfinished: async (signal: AbortSignal): Promise<Order | undefined> => {
    const { items } = await client.get<{ items: Order[] }>(
      ApiClient.withQuery("/orders", { page: 1, page_size: 1 }),
      signal
    )
    return items.find(
      ({ status }) => status === "pending" || status === "processing"
    )
  },

  get: (no: string, signal: AbortSignal) =>
    client.get<OrderDetail>(`/orders/${no}`, signal),

  status: (no: string, signal: AbortSignal) =>
    client.get<{ status: OrderStatus; received_amount: number }>(
      `/orders/${no}/status`,
      signal
    ),

  // 优惠券不可用时返回 invalid_coupon
  preview: (planId: number, period: Period, couponCode: string) =>
    client.post<OrderPreview>("/orders/preview", {
      plan_id: planId,
      period,
      coupon_code: couponCode,
    }),

  create: (order: NewOrder) =>
    client.post<{ order_no: string }>("/orders", order),

  // 不使用只在 HTTPS 下可用的 crypto.randomUUID
  newKey: (): string =>
    Array.from(crypto.getRandomValues(new Uint32Array(4)), (value) =>
      value.toString(36)
    ).join("-"),

  payments: (no: string, signal: AbortSignal) =>
    client.get<PaymentOffer[]>(`/orders/${no}/payments`, signal),

  // payable 是用户看到的金额，与实际不符时返回 quote_changed
  pay: (no: string, input: { payment_id: number; payable: number }) =>
    client.post<Checkout>(`/orders/${no}/pay`, input),

  cancel: (no: string) => client.post(`/orders/${no}/cancel`),
}
