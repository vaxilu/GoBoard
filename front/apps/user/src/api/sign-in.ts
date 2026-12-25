import type { Credentials, LoginResult } from "@goboard/shared/lib/auth-api"

import { client, tokens } from "./client"

export interface Registration extends Credentials {
  email_code: string
  invite_code: string
  captcha_token: string
}

export type CodePurpose = "register" | "reset_password"

// 不需要登录的账号接口，密码登录在 auth
export const signInApi = {
  async register(input: Registration): Promise<void> {
    const { token } = await client.post<LoginResult>("/auth/register", input)
    tokens.save(token)
  },

  // 记录邀请链接的访问
  visitInvite: (code: string) =>
    client.post<null>("/auth/invite-visit", { code }),

  sendCode: (purpose: CodePurpose, email: string, captcha_token: string) =>
    client.post<null>("/auth/email-code", { purpose, email, captcha_token }),

  resetPassword: (email: string, email_code: string, password: string) =>
    client.post<null>("/auth/reset-password", { email, email_code, password }),

  sendLoginLink: (email: string, captcha_token: string) =>
    client.post<null>("/auth/mail-link", { email, captcha_token }),

  async loginWithToken(value: string): Promise<void> {
    const { token } = await client.post<LoginResult>("/auth/token-login", {
      token: value,
    })
    tokens.save(token)
  },
}
