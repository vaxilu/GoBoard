import { DateTime } from "@goboard/shared/lib/date-time"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"

import { accountApi } from "./api/account"
import { tokens } from "./api/client"
import { subscriptionApi } from "./api/subscription"
import { CustomContent } from "./custom-content"

declare global {
  interface Window {
    // 自定义 HTML 中加载了 Crisp 时才存在
    $crisp?: { push: (command: unknown[]) => void }
  }
}

export class Crisp {
  // 把当前用户的信息告诉客服，页面里没有 Crisp 时不做任何事
  static async identify(signal: AbortSignal): Promise<void> {
    await CustomContent.ready
    if (signal.aborted || !window.$crisp) return
    const [{ email, balance }, subscription] = await Promise.all([
      accountApi.profile(signal),
      subscriptionApi.get(signal),
    ])
    const { plan_name, expired_at, upload, download, traffic_limit } =
      subscription
    const data = [
      ["Balance", Money.toInput(balance)],
      ...(plan_name ? [["Plan", plan_name]] : []),
      [
        "ExpireTime",
        expired_at
          ? DateTime.formatDate(expired_at)
          : plan_name
            ? t("长期有效")
            : "-",
      ],
      ["UsedTraffic", Traffic.format(upload + download)],
      ["AllTraffic", Traffic.format(traffic_limit)],
    ]
    window.$crisp.push(["set", "user:email", [email]])
    window.$crisp.push(["set", "session:data", [data]])
  }

  // 已退出登录时结束会话，避免下一个使用者看到聊天记录
  static signOut(): void {
    if (!tokens.get()) window.$crisp?.push(["do", "session:reset"])
  }
}
