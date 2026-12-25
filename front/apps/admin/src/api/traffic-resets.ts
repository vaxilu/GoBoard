import { ApiClient } from "@goboard/shared/lib/api-client"
import { DateTime } from "@goboard/shared/lib/date-time"
import { msg } from "@goboard/shared/lib/i18n"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type ResetSource =
  "scheduled" | "admin" | "order" | "gift_card" | "package"

export const resetSourceLabels: Record<ResetSource, string> = {
  scheduled: msg("自动重置"),
  admin: msg("管理员"),
  order: msg("订单"),
  gift_card: msg("礼品卡"),
  package: msg("流量重置包"),
}

export interface ResetLog {
  id: number
  user_id: number
  email: string
  // 重置前的已用流量
  upload: number
  download: number
  source: ResetSource
  note: string
  created_at: string
  // 不是由管理员重置时为空
  operator_email: string
}

export interface ResetLogFilter {
  user_id?: number
  q?: string
  source?: string
  // 起止日期，均包含在内，为空表示不限
  from?: string
  to?: string
}

class TrafficResets {
  private query({ from, to, ...filter }: ResetLogFilter) {
    return {
      ...filter,
      from: from && DateTime.dayStart(from),
      to: to && DateTime.dayStart(to, 1),
    }
  }

  list(
    page: Paging,
    filter: ResetLogFilter,
    signal: AbortSignal
  ): Promise<Page<ResetLog>> {
    return client.get(
      ApiClient.withQuery("/traffic-resets", {
        ...page,
        ...this.query(filter),
      }),
      signal
    )
  }

  // 最近 days 天各来源的重置次数
  stats(
    days: number,
    signal: AbortSignal
  ): Promise<Record<ResetSource, number>> {
    return client.get(`/traffic-resets/stats?days=${days}`, signal)
  }

  export(filter: ResetLogFilter): Promise<void> {
    return client.download(
      ApiClient.withQuery("/traffic-resets/export", this.query(filter)),
      "traffic-resets.csv"
    )
  }
}

export const trafficResetsApi = new TrafficResets()
