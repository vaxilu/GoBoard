import { ReturnPath } from "@goboard/shared/lib/return-path"

// 登录链接，形如 /login#token=…&redirect=%2Fservers
export class LoginLink {
  readonly token: string | null
  // 登录后打开的站内路径
  readonly redirect: string

  constructor(hash: string) {
    const params = new URLSearchParams(hash.slice(1))
    this.token = params.get("token")
    this.redirect = ReturnPath.site(params.get("redirect"))
  }
}
