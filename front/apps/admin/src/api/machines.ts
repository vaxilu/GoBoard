import type { Protocol } from "@goboard/shared/lib/protocol"

import { client, Resource } from "./client"
import type { LoadPoint, ServerLoad, ServerState } from "./servers"

export interface MachineInput {
  name: string
  notes: string
  enabled: boolean
  // 属于机器的全部节点，不提交时保持不变
  server_ids?: number[]
}

export interface MachineServer {
  id: number
  node_id: number
  name: string
  protocol: Protocol
  enabled: boolean
  state: ServerState
  // soga 需要设置证书才能提供该节点
  needs_cert: boolean
}

export interface Machine extends Omit<MachineInput, "server_ids"> {
  id: number
  servers: MachineServer[]
  status: ServerLoad | null
  last_seen_at: string | null
  created_at: string
}

export interface MachineDetail extends Machine {
  token: string
  config_token: string
  // 无法在这台机器上生效的路由规则名称
  skipped_rules: string[]
}

class MachineResource extends Resource<Machine, MachineInput> {
  get(id: number, signal: AbortSignal): Promise<MachineDetail> {
    return client.get(`${this.path}/${id}`, signal)
  }

  loads(id: number, hours: number, signal: AbortSignal): Promise<LoadPoint[]> {
    return client.get(`${this.path}/${id}/loads?hours=${hours}`, signal)
  }

  async resetToken(id: number): Promise<void> {
    await client.post(`${this.path}/${id}/reset-token`)
  }

  async resetConfigToken(id: number): Promise<void> {
    await client.post(`${this.path}/${id}/reset-config-token`)
  }
}

export const machinesApi = new MachineResource("/machines")
