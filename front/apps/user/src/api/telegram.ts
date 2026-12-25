import { client } from "./client"

export interface TelegramAccount {
  // 为空时不能绑定
  bot_username: string
  telegram_id: number | null
}

export const telegramApi = {
  get: (signal: AbortSignal) => client.get<TelegramAccount>("/telegram", signal),

  // 一次性绑定码，url 打开机器人并自动填入
  createBinding: () =>
    client.post<{ url: string; code: string; expires_at: string }>(
      "/telegram/bind-code",
      {}
    ),

  async unbind(): Promise<void> {
    await client.delete("/telegram")
  },
}
