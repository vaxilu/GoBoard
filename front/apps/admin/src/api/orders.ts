import { ApiClient } from "@goboard/shared/lib/api-client"
import type {
  OrderAmounts,
  OrderStatus,
  OrderType,
  Period,
} from "@goboard/shared/lib/billing"
import { DateTime } from "@goboard/shared/lib/date-time"
import { msg } from "@goboard/shared/lib/i18n"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type CommissionStatus = "pending" | "paid" | "invalid"

export const commissionStatuses: Record<CommissionStatus, string> = {
  pending: msg("待确认"),
  paid: msg("已发放"),
  invalid: msg("无效"),
}

export interface Order extends Required<OrderAmounts> {
  id: number
  order_no: string
  // 用户删除后为 null，email 是删除时的邮箱
  user_id: number | null
  email: string
  plan_id: number
  plan_name: string
  type: OrderType
  period: Period
  status: OrderStatus
  // 收款中存入用户余额的部分，如金额不足的付款
  credited: number
  // 没有邀请人或邀请人已删除时为 null
  inviter_id: number | null
  inviter_email: string | null
  // 没有佣金时为 null
  commission_status: CommissionStatus | null
  commission_amount: number
  commission_paid: number
  created_at: string
  paid_at: string | null
  completed_at: string | null
}

export type TransactionUsage = "order" | "balance" | "unclaimed"

export interface Transaction {
  // null 表示由管理员标记收款
  payment_id: number | null
  payment_name: string
  transaction_no: string
  amount: number
  // 其中存入余额的金额
  credited: number
  usage: TransactionUsage
  created_at: string
}

export interface OrderDetail extends Order {
  // 参与折抵的旧订单，value 为用户为它付出的金额
  sources: (Pick<Order, "id" | "order_no" | "plan_name" | "period"> & {
    value: number
  })[]
  transactions: Transaction[]
  // 最近一次发起支付使用的支付方式，没有发起过时为 null
  payment_id: number | null
  payment_name: string
  // 已发放的各级佣金，用户删除后 user_id 和 email 为 null
  commissions: {
    level: number
    user_id: number | null
    email: string | null
    amount: number
    created_at: string
  }[]
}

// 向支付平台查询的结果，前四项为支付次数，remaining 为没有来得及查询的次数，
// received 为平台已收到的金额，errors 为平台返回的失败原因
export interface SyncResult {
  checked: number
  unsupported: number
  failed: number
  remaining: number
  received: number
  errors: string[]
}

export interface OrderFilter {
  q: string
  type: string
  period: string
  status: string
  plan_id: string
  payment_id: string
  user_id: string
  // 邀请人的完整邮箱
  inviter: string
  has_commission: string
  commission_status: string
  // 起止日期，均包含在内，为空表示不限
  from: string
  to: string
  sort: string
}

export interface NewOrder {
  email: string
  plan_id: number
  period: Period
  total_amount: number
}

export const ordersApi = {
  list: (
    page: Paging,
    { from, to, ...filter }: Partial<OrderFilter>,
    signal: AbortSignal
  ) =>
    client.get<Page<Order>>(
      ApiClient.withQuery("/orders", {
        ...page,
        ...filter,
        from: from && DateTime.dayStart(from),
        to: to && DateTime.dayStart(to, 1),
      }),
      signal
    ),

  get: (id: number, signal: AbortSignal) =>
    client.get<OrderDetail>(`/orders/${id}`, signal),

  assign: (input: NewOrder) =>
    client.post<{ order_no: string }>("/orders", input),

  markPaid: (id: number) => client.post(`/orders/${id}/pay`),

  syncPayment: (id: number) =>
    client.post<SyncResult>(`/orders/${id}/sync-payment`),

  cancel: (id: number) => client.post(`/orders/${id}/cancel`),

  setCommission: (id: number, status: CommissionStatus) =>
    client.put<null>(`/orders/${id}/commission`, { status }),
}
