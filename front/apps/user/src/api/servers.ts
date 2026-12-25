import type { Protocol } from "@goboard/shared/lib/protocol"

import { client } from "./client"

export interface UserServer {
  id: number
  name: string
  protocol: Protocol
  tags: string[]
  // 此刻生效的倍率，不在任何时段内时等于 base_rate_percent
  rate_percent: number
  base_rate_percent: number
  // 服务器时区的 HH:MM，end 早于 start 时跨零点
  rate_ranges: { start: string; end: string; rate_percent: number }[]
  online: boolean
}

export interface UserServers {
  // 服务器时区与 UTC 相差的分钟数
  utc_offset: number
  servers: UserServer[]
}

export const serversApi = {
  list: (signal: AbortSignal) => client.get<UserServers>("/servers", signal),
}
