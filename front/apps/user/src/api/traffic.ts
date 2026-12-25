import type { TrafficDay } from "@goboard/shared/lib/traffic-series"

import { client } from "./client"

export interface RateUsage {
  rate_percent: number
  upload: number
  download: number
  charged: number
}

export interface UserTrafficDay extends TrafficDay {
  rates: RateUsage[]
}

export class RateUsages {
  // 合计各天的用量，按倍率从低到高排列
  static total(days: UserTrafficDay[]): RateUsage[] {
    const totals = new Map<number, RateUsage>()
    for (const item of days.flatMap(({ rates }) => rates)) {
      const sum = totals.get(item.rate_percent)
      totals.set(item.rate_percent, {
        rate_percent: item.rate_percent,
        upload: item.upload + (sum?.upload ?? 0),
        download: item.download + (sum?.download ?? 0),
        charged: item.charged + (sum?.charged ?? 0),
      })
    }
    return [...totals.values()].sort((a, b) => a.rate_percent - b.rate_percent)
  }
}

export const trafficApi = {
  recent: (signal: AbortSignal) =>
    client.get<UserTrafficDay[]>("/traffic?days=30", signal),
  // 保留的全部记录
  all: (signal: AbortSignal) =>
    client.get<UserTrafficDay[]>("/traffic?days=90", signal),
}
