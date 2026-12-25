import type { Protocol } from "@goboard/shared/lib/protocol"

import { client, Resource } from "./client"

export interface ServerLoad {
  cpu: number
  mem_used: number
  mem_total: number
  swap_used: number
  swap_total: number
  disk_used: number
  disk_total: number
  uptime: number
}

// 一段时间内的平均使用率，单位为百分比，没有上报时为 null
export interface LoadPoint {
  at: string
  cpu: number | null
  mem: number | null
  swap: number | null
  disk: number | null
}

// idle 表示节点在线，但近期没有上报流量
export type ServerState = "normal" | "idle" | "offline"

export interface RateRange {
  // 服务器时区的 HH:MM，end 早于 start 时跨零点
  start: string
  end: string
  rate_percent: number
}

export interface ServerSummary {
  id: number
  // soga 使用的节点 ID，子节点没有
  node_id: number | null
  parent_id: number | null
  machine_id: number | null
  name: string
  protocol: Protocol
  host: string
  port: number
  rate_percent: number
  rate_ranges: RateRange[]
  current_rate_percent: number
  speed_limit: number | null
  visible: boolean
  enabled: boolean
  tags: string[]
  group_ids: number[]
  upload: number
  download: number
  traffic_limit: number | null
  stop_on_limit: boolean
  traffic_reset_day: number | null
  traffic_reset_at: string | null
  state: ServerState
  last_seen_at: string | null
  last_pull_at: string | null
  last_push_at: string | null
  online_users: number
  status: ServerLoad | null
}

export interface ServerConfig {
  port: number
  stream_type?: string
  tls_type?: string
  path?: string
  service_name?: string
  flow?: string
  decryption?: string
  xhttp_settings?: {
    host?: string
    path?: string
    mode?: string
    extra?: Record<string, unknown>
  }
  ech_key?: string
  server_names?: string[]
  private_key?: string
  short_ids?: string[]
  dest?: string
  cipher?: string
  password?: string
  obfs?: string
  host?: string
  obfs_password?: string
  up_mbps?: number | null
  down_mbps?: number | null
  padding_scheme?: string[]
  transport?: string
  traffic_pattern?: string
}

// 只影响订阅内容、不下发给节点的参数
export interface ServerClient {
  sni?: string
  host?: string
  alpn?: string[]
  fingerprint?: string
  allow_insecure?: boolean
  encryption?: string
  ports?: string
  hop_interval?: number | null
  up_mbps?: number | null
  down_mbps?: number | null
  multiplexing?: string
  // 只用于子节点：入口由 CDN 或反向代理提供 TLS、不使用父节点的 ECH
  entry_tls?: boolean
  no_ech?: boolean
}

export interface ServerDetail extends ServerSummary {
  config: ServerConfig
  client: ServerClient
  // 子节点没有密钥和配置令牌
  api_key?: string
  config_token?: string
}

export type ServerInput = Pick<
  ServerDetail,
  | "node_id"
  | "parent_id"
  | "machine_id"
  | "name"
  | "protocol"
  | "host"
  | "port"
  | "rate_percent"
  | "rate_ranges"
  | "speed_limit"
  | "visible"
  | "enabled"
  | "tags"
  | "group_ids"
  | "traffic_limit"
  | "stop_on_limit"
  | "traffic_reset_day"
  | "config"
  | "client"
>

export type ServerPatch = Partial<
  Pick<
    ServerInput,
    "visible" | "enabled" | "rate_percent" | "tags" | "group_ids"
  >
>

export type KeyKind =
  "reality" | "short_id" | "ech" | "shadowsocks" | "obfs_password" | "vless"

export interface GeneratedKeys {
  private_key?: string
  public_key?: string
  short_id?: string
  ech_key?: string
  password?: string
  obfs_password?: string
  decryption?: string
  encryption?: string
}

class ServerResource extends Resource<ServerSummary, ServerInput> {
  get(id: number, signal?: AbortSignal): Promise<ServerDetail> {
    return client.get(`${this.path}/${id}`, signal)
  }

  // param 对 ech 是外层握手的域名，对 shadowsocks 是加密方式
  generate(kind: KeyKind, param = ""): Promise<GeneratedKeys> {
    const query = new URLSearchParams({ kind, param })
    return client.get(`${this.path}/keys?${query}`)
  }

  copy(id: number): Promise<{ id: number }> {
    return client.post(`${this.path}/${id}/copy`)
  }

  async resetKey(id: number): Promise<void> {
    await client.post(`${this.path}/${id}/reset-key`)
  }

  async resetConfigToken(id: number): Promise<void> {
    await client.post(`${this.path}/${id}/reset-config-token`)
  }

  loads(id: number, hours: number, signal: AbortSignal): Promise<LoadPoint[]> {
    return client.get(`${this.path}/${id}/loads?hours=${hours}`, signal)
  }

  async sort(ids: number[]): Promise<void> {
    await client.post(`${this.path}/sort`, { ids })
  }

  async batchUpdate(ids: number[], patch: ServerPatch): Promise<void> {
    await client.post(`${this.path}/batch-update`, { ids, ...patch })
  }

  async batchDelete(ids: number[]): Promise<void> {
    await client.post(`${this.path}/batch-delete`, { ids })
  }

  async resetTraffic(ids: number[]): Promise<void> {
    await client.post(`${this.path}/batch-reset-traffic`, { ids })
  }
}

export const serversApi = new ServerResource("/servers")
