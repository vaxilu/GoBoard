import type { Location } from "react-router"

// 登录过期时要回到的页面，存在浏览历史的 state 中，不出现在地址里
export class ReturnPath {
  static state({ pathname, search }: Location): { from: string } {
    return { from: pathname + search }
  }

  static of(state: unknown): string {
    if (typeof state !== "object" || state === null || !("from" in state)) {
      return "/"
    }
    return ReturnPath.site(state.from)
  }

  // 不是站内路径时返回首页，防止跳转到其他网站
  static site(path: unknown): string {
    if (typeof path !== "string" || !path.startsWith("/")) return "/"
    const base = "https://site.invalid"
    if (!URL.canParse(path, base)) return "/"
    const url = new URL(path, base)
    // /.//example.com 解析后的路径也以 // 开头
    if (url.origin !== base || url.pathname.startsWith("//")) return "/"
    return url.pathname + url.search
  }
}
