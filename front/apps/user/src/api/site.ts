import type { ThemeColor } from "@goboard/shared/components/theme-provider"

import { client } from "./client"

export interface SiteConfig {
  name: string
  description: string
  logo_url: string
  tos_url: string
  registration_enabled: boolean
  invite_required: boolean
  email_verification_enabled: boolean
  login_by_mail_link: boolean
  password_reset_enabled: boolean
  // 站点是否发送到期与流量提醒
  remind_enabled: boolean
  // 允许注册的邮箱后缀，为空表示不限
  email_suffixes: string[]
  captcha: {
    type: "recaptcha" | "recaptcha_v3" | "turnstile"
    site_key: string
  } | null
  appearance: {
    theme_color: ThemeColor | `#${string}`
    allow_custom_theme: boolean
    background_url: string
    custom_html: string
  }
}

// 登录后才能读取的站点配置
export interface PrivateConfig {
  currency: string
  currency_symbol: string
  withdraw_enabled: boolean
  // 单位分
  withdraw_min: number
  withdraw_methods: string[]
  distribution_enabled: boolean
  distribution_rates: [number, number, number]
  telegram_bot_enabled: boolean
  telegram_discuss_link: string
  ticket_must_wait_reply: boolean
  // 没有设置网址时，用当前域名拼出的地址也使用 HTTPS
  force_https: boolean
  // 站点自己的客户端，没有时为空
  app: {
    windows_version: string
    windows_download_url: string
    macos_version: string
    macos_download_url: string
    android_version: string
    android_download_url: string
  }
}

export const siteApi = {
  config: (signal: AbortSignal) => client.get<SiteConfig>("/config", signal),

  // 首次渲染前的站点配置，避免先显示默认外观再变化。后端提供页面时直接写在页面里；
  // 3 秒内读取不到时返回 undefined，先显示页面
  initial: async (): Promise<SiteConfig | undefined> => {
    const embedded = document.getElementById("site-config")
    if (embedded) return JSON.parse(embedded.textContent) as SiteConfig
    return siteApi.config(AbortSignal.timeout(3000)).catch(() => undefined)
  },

  privateConfig: (signal: AbortSignal) =>
    client.get<PrivateConfig>("/config/private", signal),
}
