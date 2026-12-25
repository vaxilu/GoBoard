import type { Period } from "@goboard/shared/lib/billing"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type CouponType = "amount" | "percent"

export interface CouponInput {
  // 新建时留空则自动生成
  code: string
  name: string
  type: CouponType
  // 减免的金额（分）或百分比
  value: number
  enabled: boolean
  // 次数为 null、套餐和周期为空时不限
  max_uses: number | null
  max_per_user: number | null
  plan_ids: number[]
  periods: Period[]
  starts_at: string | null
  ends_at: string | null
}

export type CouponStatus =
  "available" | "upcoming" | "expired" | "used" | "disabled"

export interface Coupon extends CouponInput {
  id: number
  status: CouponStatus
  used_count: number
  created_at: string
}

export interface CouponFilter {
  q: string
  type: string
  status: string
  sort: string
}

const path = "/coupons"

export const couponsApi = {
  list: (page: Paging, filter: CouponFilter, signal: AbortSignal) =>
    client.get<Page<Coupon>>(
      ApiClient.withQuery(path, { ...filter, ...page }),
      signal
    ),

  create: (input: CouponInput) => client.post(path, input),

  // 生成券码不同、其余相同的多张优惠券，下载券码
  // requestId 标识一次提交，重试时下载同一批券码
  generate: (input: CouponInput, count: number, requestId: string) =>
    client.download(`${path}/generate`, "coupons.csv", {
      ...input,
      count,
      request_id: requestId,
    }),

  update: (id: number, input: CouponInput) =>
    client.put(`${path}/${id}`, input),

  setEnabled: async (id: number, enabled: boolean): Promise<void> => {
    await client.put(`${path}/${id}/enabled`, { enabled })
  },

  delete: (id: number) => client.delete(`${path}/${id}`),
}
