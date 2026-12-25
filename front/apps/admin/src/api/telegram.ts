import { client } from "./client"

export interface TelegramStatus {
  // 没有为已保存的令牌设置过 webhook 时为 false，其余字段为空
  registered: boolean
  username: string
  url: string
  // Telegram 使用的网址与当前设置不同
  outdated: boolean
  // 设置一分钟后仍有 Telegram 的请求因密钥不正确被拒绝
  rejected: boolean
  pending: number
  // 最近一次投递失败的原因，恢复后不会清除
  last_error: string
  last_error_at: string | null
  // 能收到通知的管理员数
  admins: number
}

export const telegramApi = {
  status: (signal: AbortSignal) =>
    client.get<TelegramStatus>("/telegram", signal),

  register: () => client.post<null>("/telegram/webhook", {}),
}
