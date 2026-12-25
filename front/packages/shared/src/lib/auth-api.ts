import type { ApiClient } from "./api-client"
import type { TokenStore } from "./token-store"

export interface Credentials {
  email: string
  password: string
}

export interface LoginResult {
  token: string
  expires_at: string
}

export interface Profile {
  id: number
  email: string
  created_at: string
}

export interface Session {
  id: number
  user_agent: string
  ip: string
  created_at: string
  last_seen_at: string
  current: boolean
}

export class AuthApi {
  private readonly client: ApiClient
  private readonly tokens: TokenStore

  constructor(client: ApiClient, tokens: TokenStore) {
    this.client = client
    this.tokens = tokens
  }

  async login(credentials: Credentials): Promise<void> {
    const { token } = await this.client.post<LoginResult>(
      "/auth/login",
      credentials
    )
    this.tokens.save(token)
  }

  // 修改密码会使旧令牌失效，需要保存新签发的令牌
  async changePassword(
    current: string,
    next: string,
    unbindTelegram = true
  ): Promise<void> {
    const old = this.tokens.get()
    const { token } = await this.client.put<LoginResult>("/password", {
      current_password: current,
      new_password: next,
      unbind_telegram: unbindTelegram,
    })
    // 等待期间已退出或换了账号时，不能再写回登录状态
    if (this.tokens.get() === old) this.tokens.save(token)
  }

  // 立即退出本机，不等待服务器注销会话
  logout(): void {
    this.client.post("/auth/logout").catch(() => {})
    this.tokens.clear()
  }

  sessions(signal: AbortSignal): Promise<Session[]> {
    return this.client.get("/sessions", signal)
  }

  async revokeSession(id: number): Promise<void> {
    await this.client.delete(`/sessions/${id}`)
  }

  async revokeOtherSessions(): Promise<void> {
    await this.client.delete("/sessions")
  }

  profile(signal?: AbortSignal): Promise<Profile> {
    return this.client.get<Profile>("/profile", signal)
  }
}
