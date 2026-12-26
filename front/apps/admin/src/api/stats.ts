import type { DateRange } from "@goboard/shared/components/date-range-field"
import { ApiClient } from "@goboard/shared/lib/api-client"
import { I18n } from "@goboard/shared/lib/i18n"
import type { TrafficDay } from "@goboard/shared/lib/traffic-series"

import { client } from "./client"

// 本期截至现在，以及上期截至同一时刻的数值
export interface Comparison {
  current: number
  previous: number
}

export class Comparisons {
  // 带正负号的变化率，previous 不能为 0
  static change({ current, previous }: Comparison): string {
    return I18n.number(current / previous - 1, {
      style: "percent",
      maximumFractionDigits: 1,
      signDisplay: "exceptZero",
    })
  }
}

export interface Overview {
  // 服务器时区的日期
  today: string
  today_revenue: Comparison
  month_revenue: Comparison
  // 本月发放的佣金
  month_commission: Comparison
  new_users: Comparison
  // 含今天在内的近 30 天，按服务器日期升序，流量为上下行之和
  new_users_daily: number[]
  traffic_daily: number[]
  waiting_tickets: number
  pending_commissions: number
  // 待审核的提现数
  pending_withdrawals: number
  user_count: number
  active_user_count: number
  online_user_count: number
  online_device_count: number
  server_count: number
  online_server_count: number
  today_traffic: { upload: number; download: number }
  month_traffic: { upload: number; download: number }
  total_traffic: { upload: number; download: number }
}

export interface RevenueDay {
  date: string
  revenue: number
  revenue_count: number
  commission: number
  commission_count: number
}

export interface TrafficRank {
  id: number
  // 节点已删除时为空
  name: string
  value: number
  // 用于比较的本期与上期流量。范围含今天且多于一天时，两者都不含各自的最后一天；上期超出保留时间时为 null
  compared: number
  previous: number | null
}

export interface InviterRank {
  id: number
  email: string
  invitees: number
  commission: number
}

export interface PayerRank {
  id: number
  email: string
  amount: number
  count: number
}

// 用户流量明细保留的天数，包括今天
export const TRAFFIC_KEPT_DAYS = 90

const report =
  <T>(name: string) =>
  (range: DateRange, signal: AbortSignal) =>
    client.get<T[]>(ApiClient.withQuery(`/stats/${name}`, { ...range }), signal)

export const statsApi = {
  overview: (signal: AbortSignal) => client.get<Overview>("/overview", signal),
  // 每天一项，没有数据的日期为零
  revenue: report<RevenueDay>("revenue"),
  traffic: report<TrafficDay>("traffic"),
  servers: report<TrafficRank>("servers"),
  users: report<TrafficRank>("users"),
  inviters: report<InviterRank>("inviters"),
  payers: report<PayerRank>("payers"),
  exportRevenue: (range: DateRange) =>
    client.download(
      ApiClient.withQuery("/stats/revenue/export", { ...range }),
      "revenue.csv"
    ),
}
