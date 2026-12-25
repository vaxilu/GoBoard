import { client, Resource } from "./client"

export type RouteAction = "block" | "direct" | "dns" | "proxy"

export interface RouteRuleInput {
  name: string
  action: RouteAction
  matches: string[]
  all_servers: boolean
  // 只在 all_servers 为 false 时使用
  server_ids: number[]
  // 逗号分隔的地址，只用于 dns
  dns: string
  // 只用于 proxy
  outbound_id: number | null
}

export interface RouteRule extends RouteRuleInput {
  id: number
}

export type OutboundType =
  | "socks"
  | "http"
  | "ss"
  | "trojan"
  | "vmess"
  | "vless"
  | "anytls"
  | "hysteria2"

// 密钥已设置时返回遮盖值，原样提交表示不修改
export interface OutboundSettings {
  server: string
  port: number
  username?: string
  password?: string
  uuid?: string
  cipher?: string
  flow?: string
  network?: string
  ws_path?: string
  service_name?: string
  tls?: boolean
  sni?: string
  skip_cert_verify?: boolean
  reality_public_key?: string
  reality_short_id?: string
  obfs_param?: string
}

export interface OutboundInput {
  name: string
  type: OutboundType
  settings: OutboundSettings
}

export interface Outbound extends OutboundInput {
  id: number
  rule_count: number
}

class RouteRuleResource extends Resource<RouteRule, RouteRuleInput> {
  async sort(ids: number[]): Promise<void> {
    await client.post(`${this.path}/sort`, { ids })
  }
}

export const routeRulesApi = new RouteRuleResource("/route-rules")
export const outboundsApi = new Resource<Outbound, OutboundInput>("/outbounds")
