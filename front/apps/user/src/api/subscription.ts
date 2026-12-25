import type { SubscriptionStatus } from "@goboard/shared/components/status-badge"

import { client } from "./client"

export interface Subscription {
  status: SubscriptionStatus
  plan_id: number | null
  plan_name: string | null
  upload: number
  download: number
  traffic_limit: number
  expired_at: string | null
  next_reset_at: string | null
  speed_limit: number | null
  device_limit: number | null
  online_devices: number
  balance: number
  // 站点没有设置网址时只有路径
  subscribe_url: string
}

export const subscriptionApi = {
  get: (signal: AbortSignal) =>
    client.get<Subscription>("/subscription", signal),

  reset: (unbindTelegram: boolean) =>
    client.post("/subscription/reset", { unbind_telegram: unbindTelegram }),
}
