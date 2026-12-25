import type { Profile } from "@goboard/shared/lib/auth-api"

import { client } from "./client"

export interface Reminders {
  remind_expire: boolean
  remind_traffic: boolean
}

export interface UserProfile extends Profile, Reminders {
  // 单位分
  balance: number
}

export const accountApi = {
  profile: (signal: AbortSignal) => client.get<UserProfile>("/profile", signal),

  setReminders: (input: Reminders) => client.put<null>("/reminders", input),
}
