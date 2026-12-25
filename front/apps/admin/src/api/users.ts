import type { SubscriptionStatus } from "@goboard/shared/components/status-badge"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Credentials } from "@goboard/shared/lib/auth-api"
import type { Selection } from "@goboard/shared/lib/list-state"
import type { Paging } from "@goboard/shared/lib/paging"
import type { TrafficDay } from "@goboard/shared/lib/traffic-series"

import { client, type Page } from "./client"

export type UserStatus = SubscriptionStatus | "banned"

export interface User {
  id: number
  version: number
  email: string
  plan_id: number | null
  plan_name: string | null
  group_name: string | null
  upload: number
  download: number
  traffic_limit: number
  expired_at: string | null
  next_reset_at: string | null
  speed_limit: number | null
  device_limit: number | null
  balance: number
  commission_balance: number
  banned: boolean
  is_admin: boolean
  status: UserStatus
  online_devices: number
  remarks: string
  last_login_at: string | null
  // 没有记录时为 null，最多延迟 5 分钟
  last_online_at: string | null
  created_at: string
}

export type CommissionMode = "system" | "every" | "first"

export interface UserDetail extends User {
  uuid: string
  // 减免的百分比
  discount: number | null
  commission_mode: CommissionMode
  commission_rate: number | null
  inviter_id: number | null
  inviter_email: string
  invitee_count: number
  telegram_id: number | null
  remind_expire: boolean
  remind_traffic: boolean
  last_reset_at: string | null
  reset_count: number
  // 没有设置用户端网址时为空串
  subscribe_url: string
}

export type UserInput = Pick<
  UserDetail,
  | "version"
  | "email"
  | "plan_id"
  | "expired_at"
  | "traffic_limit"
  | "speed_limit"
  | "device_limit"
  | "banned"
  | "is_admin"
  | "discount"
  | "commission_mode"
  | "commission_rate"
  | "remarks"
  | "remind_expire"
  | "remind_traffic"
> & {
  // null 表示不修改
  upload: number | null
  download: number | null
  // null 表示不修改，空串表示清除
  inviter_email: string | null
}

export type NewUser = Credentials &
  Pick<
    UserDetail,
    | "plan_id"
    | "expired_at"
    | "inviter_email"
    | "discount"
    | "balance"
    | "remarks"
  >

export interface GenerateInput {
  request_id: string
  prefix: string
  // 按“前缀_序号”编号，否则在前缀后接随机字符
  numbered: boolean
  domain: string
  count: number
  // 空串表示每个用户使用不同的随机密码
  password: string
  plan_id: number | null
  expired_at: string | null
  remarks: string
}

export type ConditionOp =
  | "eq"
  | "ne"
  | "gt"
  | "gte"
  | "lt"
  | "lte"
  | "contains"
  | "not_contains"
  | "on_day"
  | "empty"
  | "not_empty"

export interface UserCondition {
  field: string
  op: ConditionOp
  // empty 与 not_empty 没有值
  value?: string | number | boolean
}

export interface UserFilter {
  q: string
  plan_id: number | null
  status: string
  // 高级条件之间的关系
  match: "all" | "any"
  conditions: UserCondition[]
}

export type UserScope =
  | { scope: "all" }
  | { scope: "filter"; filter: UserFilter }
  | { scope: "users"; user_ids: number[] }

export class UserScopes {
  static of({ ids, all }: Selection, filter: UserFilter): UserScope {
    if (!all) return { scope: "users", user_ids: [...ids] }
    const { q, plan_id, status, conditions } = filter
    return q || plan_id !== null || status || conditions.length > 0
      ? { scope: "filter", filter }
      : { scope: "all" }
  }
}

export interface ScopeSummary {
  total: number
  // 群发邮件时的收件人数
  recipients: number
  // 没有套餐也没有到期时间的人数，更换套餐时如果不指定到期时间，将长期有效
  no_expiry: number
}

export type BatchAction =
  | "ban"
  | "unban"
  | "reset_traffic"
  | "reset_subscription"
  | "extend"
  | "set_plan"
  | "delete"

export interface BatchParams {
  days?: number
  plan_id?: number
  // 更换套餐时不传则保持不变
  expired_at?: string
  note?: string
}

export interface UserBatch {
  id: number
  action: BatchAction
  params: BatchParams
  // failed 可以继续执行；revoked 是操作者的密码或账号状态变化后停止
  status: "running" | "failed" | "stopped" | "revoked" | "done"
  total: number
  processed: number
  // 实际发生变化的人数
  changed: number
  created_at: string
  operator_email: string
}

export interface UserTrafficDay extends TrafficDay {
  rates: {
    rate_percent: number
    upload: number
    download: number
    charged: number
  }[]
}

export type BalanceAccount = "balance" | "commission"

export interface Commission {
  id: number
  // 1 为直接邀请人
  level: number
  amount: number
  created_at: string
  order_id: number
  order_no: string
  buyer_email: string
}

export interface BalanceLog {
  id: number
  account: BalanceAccount
  kind: string
  amount: number
  balance_after: number
  ref: string
  note: string
  created_at: string
  // 由系统变动时为空
  operator_email: string
}

export interface UserSession {
  id: number
  audience: "user" | "admin"
  user_agent: string
  ip: string
  created_at: string
  last_seen_at: string
}

class UserResource {
  list(
    page: Paging,
    { conditions, match, ...filter }: UserFilter,
    sort: string,
    signal: AbortSignal
  ): Promise<Page<User>> {
    const advanced = conditions.length > 0
    return client.get(
      ApiClient.withQuery("/users", {
        ...page,
        ...filter,
        match: advanced ? match : "",
        conditions: advanced ? JSON.stringify(conditions) : "",
        sort,
      }),
      signal
    )
  }

  get(id: number, signal?: AbortSignal): Promise<UserDetail> {
    return client.get(`/users/${id}`, signal)
  }

  async create(input: NewUser): Promise<void> {
    await client.post("/users", input)
  }

  // 生成的密码只在下载的文件里出现一次
  generate(input: GenerateInput): Promise<void> {
    return client.download("/users/generate", "users.csv", input)
  }

  async update(id: number, input: UserInput): Promise<void> {
    await client.put(`/users/${id}`, input)
  }

  async setPassword(id: number, password: string): Promise<void> {
    await client.put(`/users/${id}/password`, { password })
  }

  // current 是操作者看到的余额，与实际不符时接口拒绝调整
  async adjustBalance(
    id: number,
    input: {
      account: BalanceAccount
      amount: number
      current: number
      note: string
    }
  ): Promise<void> {
    await client.post(`/users/${id}/balance`, input)
  }

  commissions(
    id: number,
    page: Paging,
    signal: AbortSignal
  ): Promise<Page<Commission>> {
    return client.get(
      ApiClient.withQuery(`/users/${id}/commissions`, {
        ...page,
      }),
      signal
    )
  }

  balanceLogs(
    id: number,
    page: Paging,
    signal: AbortSignal
  ): Promise<Page<BalanceLog>> {
    return client.get(
      ApiClient.withQuery(`/users/${id}/balance-logs`, {
        ...page,
      }),
      signal
    )
  }

  traffic(id: number, signal: AbortSignal): Promise<UserTrafficDay[]> {
    return client.get(`/users/${id}/traffic`, signal)
  }

  sessions(id: number, signal: AbortSignal): Promise<UserSession[]> {
    return client.get(`/users/${id}/sessions`, signal)
  }

  // 不传 session 时退出全部设备
  async revokeSession(id: number, session?: number): Promise<void> {
    await client.delete(`/users/${id}/sessions${session ? `/${session}` : ""}`)
  }

  async unbindTelegram(id: number): Promise<void> {
    await client.delete(`/users/${id}/telegram`)
  }

  async resetTraffic(id: number, note: string): Promise<void> {
    await client.post(`/users/${id}/reset-traffic`, { note })
  }

  async resetSubscription(id: number): Promise<void> {
    await client.post(`/users/${id}/reset-subscription`)
  }

  async delete(id: number): Promise<void> {
    await client.delete(`/users/${id}`)
  }

  summary(scope: UserScope): Promise<ScopeSummary> {
    return client.post("/users/summary", scope)
  }

  export(scope: UserScope, withSubscribeURL: boolean): Promise<void> {
    return client.download("/users/export", "users.csv", {
      ...scope,
      with_subscribe_url: withSubscribeURL,
    })
  }

  // 进行中和最近一天内结束的批量操作
  batches(signal: AbortSignal): Promise<UserBatch[]> {
    return client.get("/users/batches", signal)
  }

  // expected 是操作者确认的人数，符合条件的人数明显增加时接口拒绝执行
  async startBatch(
    input: UserScope &
      BatchParams & {
        request_id: string
        action: BatchAction
        expected: number
      }
  ): Promise<void> {
    await client.post("/users/batches", input)
  }

  async resumeBatch(id: number): Promise<void> {
    await client.post(`/users/batches/${id}/resume`)
  }

  async stopBatch(id: number): Promise<void> {
    await client.post(`/users/batches/${id}/stop`)
  }
}

export const usersApi = new UserResource()
