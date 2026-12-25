import type { Profile } from "@goboard/shared/lib/auth-api"

import { client } from "./client"

export interface AdminProfile extends Profile {
  // 绑定的 Telegram 账号，未绑定时为 null
  telegram_id: number | null
}

export const accountApi = {
  profile: (signal: AbortSignal) =>
    client.get<AdminProfile>("/profile", signal),
}
