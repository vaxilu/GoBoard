import type { WithdrawalStatus } from "@goboard/shared/components/withdrawal"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface InviteCode {
  code: string
  visits: number
  created_at: string
  // 一次性邀请码已被使用
  used: boolean
}

// 金额单位为分，比例为百分比
export interface InviteOverview {
  // 可用的在前
  codes: InviteCode[]
  code_limit: number
  code_reusable: boolean
  invitee_count: number
  commission_balance: number
  earned: number
  pending: number
  commission_rate: number
  first_order_only: boolean
  // 订单完成后到账的天数，auto_confirm 为 false 时改为审核后到账
  hold_days: number
  auto_confirm: boolean
  // 有待审核的提现，此时不能再申请
  withdrawal_pending: boolean
}

export interface Commission {
  id: number
  // 1 为直接邀请的用户
  level: number
  // 已遮盖
  email: string
  order_no: string
  // 计算佣金的在线支付金额
  order_amount: number
  amount: number
  created_at: string
}

export interface Withdrawal {
  id: number
  amount: number
  method: string
  account: string
  status: WithdrawalStatus
  note: string
  ticket_id: number
  created_at: string
  reviewed_at: string | null
}

export interface WithdrawalInput {
  amount: number
  method: string
  account: string
}

const list = <T>(path: string, page: Paging, signal: AbortSignal) =>
  client.get<{ items: T[]; total: number }>(
    ApiClient.withQuery(path, { ...page }),
    signal
  )

export const invitesApi = {
  overview: (signal: AbortSignal) =>
    client.get<InviteOverview>("/invites", signal),

  generate: () => client.post<null>("/invites"),

  link: (code: string) => `${window.location.origin}/register?code=${code}`,

  commissions: (page: Paging, signal: AbortSignal) =>
    list<Commission>("/commissions", page, signal),

  transfer: (amount: number) =>
    client.post<null>("/commissions/transfer", { amount }),

  withdrawals: (page: Paging, signal: AbortSignal) =>
    list<Withdrawal>("/withdrawals", page, signal),

  withdraw: (input: WithdrawalInput) =>
    client.post<{ ticket_id: number }>("/withdrawals", input),
}
