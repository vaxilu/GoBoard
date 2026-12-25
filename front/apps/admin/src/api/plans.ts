import type { Prices } from "@goboard/shared/lib/billing"

import type { ResetMethod } from "../reset-methods"
import { client, Resource } from "./client"

export interface PlanInput {
  name: string
  group_id: number
  traffic_limit: number
  speed_limit: number | null
  device_limit: number | null
  reset_method: ResetMethod
  prices: Prices
  visible: boolean
  sellable: boolean
  renewable: boolean
  capacity: number | null
  tags: string[]
  description: string
  sort: number
}

export interface Plan extends PlanInput {
  id: number
  group_name: string
  user_count: number
  // 其中未过期的用户数
  active_user_count: number
}

export type PlanSwitches = Pick<Plan, "visible" | "sellable" | "renewable">

class PlanResource extends Resource<Plan, PlanInput> {
  // syncUsers 为真时把额度、限速和设备数同步给已有用户
  async save(id: number, input: PlanInput, syncUsers: boolean): Promise<void> {
    await client.put(`${this.path}/${id}`, {
      ...input,
      force_update: syncUsers,
    })
  }

  async setSwitches(id: number, switches: PlanSwitches): Promise<void> {
    await client.put(`${this.path}/${id}/switches`, switches)
  }

  async sort(ids: number[]): Promise<void> {
    await client.post(`${this.path}/sort`, { ids })
  }
}

export const plansApi = new PlanResource("/plans")
