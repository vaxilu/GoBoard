import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, Resource, type Page } from "./client"

export type GatewayFieldKind = "text" | "long" | "url" | "secret" | "currency"

export interface GatewayField {
  key: string
  // 已按界面语言翻译
  label: string
  kind: GatewayFieldKind
  required: boolean
  default: string
  // 不为空时只能从中选择
  options: string[]
}

export interface Gateway {
  code: string
  name: string
  // 固定的结算货币，为空时由配置项 currency 决定
  currency: string
  // 能否主动查询付款情况
  queryable: boolean
  fields: GatewayField[]
}

export interface PaymentInput {
  name: string
  icon_url: string
  gateway: string
  // 键为 GatewayField.key，密钥为遮盖值时表示不修改
  config: Record<string, string>
  notify_origin: string
  // 单位为分
  fee_fixed: number
  // 单位为 0.01%
  fee_rate: number
  // 1 单位站点货币折合的结算货币，两者相同时为空
  exchange_rate: string
  enabled: boolean
}

export interface Payment extends PaymentInput {
  id: number
  notify_url: string
  currency: string
  created_at: string
}

export type PaymentIssueKind =
  | "signature"
  | "merchant"
  | "malformed"
  | "order"
  | "currency"
  | "amount"
  | "uncredited"
  | "duplicate"
  | "checkout"
  | "query"

export interface PaymentIssue {
  id: number
  payment_name: string
  kind: PaymentIssueKind
  // 来源不可信时为空
  order_no: string
  order_id: number | null
  transaction_no: string
  // 这笔流水已入账的金额，没有入账时为 null
  credited_amount: number | null
  expected: string
  received: string
  ip: string
  occurrences: number
  created_at: string
  last_at: string
}

class PaymentsApi extends Resource<Payment, PaymentInput> {
  gateways(signal: AbortSignal): Promise<Gateway[]> {
    return client.get(`${this.path}/gateways`, signal)
  }

  issues(page: Paging, signal: AbortSignal): Promise<Page<PaymentIssue>> {
    return client.get(
      ApiClient.withQuery(`${this.path}/issues`, {
        ...page,
      }),
      signal
    )
  }

  async setEnabled(id: number, enabled: boolean): Promise<void> {
    await client.put(`${this.path}/${id}/enabled`, { enabled })
  }

  async sort(ids: number[]): Promise<void> {
    await client.post(`${this.path}/sort`, { ids })
  }
}

export const paymentsApi = new PaymentsApi("/payments")
