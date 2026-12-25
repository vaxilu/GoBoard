import { Resource } from "./client"

export interface GroupInput {
  name: string
}

export interface Group extends GroupInput {
  id: number
  server_count: number
  plan_count: number
  user_count: number
}

export const groupsApi = new Resource<Group, GroupInput>("/groups")
