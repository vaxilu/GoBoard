import type { ThemeColor } from "@goboard/shared/components/theme-provider"
import type { ResetMethod } from "@goboard/shared/lib/billing"

import { client } from "./client"

export interface SiteSettings {
  name: string
  description: string
  site_url: string
  subscribe_urls: string[]
  logo_url: string
  tos_url: string
  registration_enabled: boolean
  force_https: boolean
  trial_plan_id: number | null
  trial_hours: number
  trial_minutes: number
  currency: string
  currency_symbol: string
  ticket_must_wait_reply: boolean
}

export type CaptchaType = "recaptcha" | "recaptcha_v3" | "turnstile"

export interface SafeSettings {
  email_verification_enabled: boolean
  email_alias_blocked: boolean
  email_suffix_whitelist_enabled: boolean
  email_suffix_whitelist: string[]
  login_by_mail_link: boolean
  site_host_only: boolean
  admin_path: string
  admin_host: string
  captcha_enabled: boolean
  captcha_type: CaptchaType
  recaptcha_site_key: string
  recaptcha_secret_key: string
  recaptcha_v3_site_key: string
  recaptcha_v3_secret_key: string
  recaptcha_v3_min_score: number
  turnstile_site_key: string
  turnstile_secret_key: string
  register_limit_enabled: boolean
  register_limit_count: number
  register_limit_minutes: number
  password_limit_enabled: boolean
  password_limit_count: number
  password_limit_minutes: number
}

export interface SubscribeSettings {
  path: string
  default_reset_method: ResetMethod
  plan_change_enabled: boolean
  surplus_enabled: boolean
  reset_on_renewal: boolean
  reset_on_plan_change: boolean
  show_info_nodes: boolean
  show_protocol_in_name: boolean
  show_tags_in_name: boolean
  default_remind_expire: boolean
  default_remind_traffic: boolean
}

export interface InviteSettings {
  invite_required: boolean
  code_limit: number
  code_reusable: boolean
  commission_rate: number
  commission_first_order_only: boolean
  commission_auto_confirm: boolean
  withdraw_enabled: boolean
  // 单位分
  withdraw_min: number
  withdraw_methods: string[]
  distribution_enabled: boolean
  distribution_rate_l1: number
  distribution_rate_l2: number
  distribution_rate_l3: number
}

export interface ServerSettings {
  node_key: string
  pull_interval: number
  push_interval: number
}

export type EmailEncryption = "none" | "tls" | "starttls"

export interface EmailSettings {
  host: string
  port: number
  encryption: EmailEncryption
  username: string
  password: string
  from_address: string
  remind_enabled: boolean
}

export interface TelegramSettings {
  bot_enabled: boolean
  bot_token: string
  webhook_url: string
  discuss_link: string
  ticket_notify_enabled: boolean
  payment_notify_enabled: boolean
  server_notify_enabled: boolean
  welcome_text: string
  help_text: string
  group_ids: string[]
}

export interface AppSettings {
  windows_version: string
  windows_download_url: string
  macos_version: string
  macos_download_url: string
  android_version: string
  android_download_url: string
}

export interface AppearanceSettings {
  theme_color: ThemeColor | `#${string}`
  allow_custom_theme: boolean
  background_url: string
  custom_html: string
  external_origins: string[]
}

export interface BackupSettings {
  enabled: boolean
  // HH:MM，服务器所在时区
  time: string
  keep: number
  upload_enabled: boolean
  endpoint: string
  region: string
  bucket: string
  prefix: string
  access_key: string
  secret_key: string
}

export interface Settings {
  site: SiteSettings
  safe: SafeSettings
  subscribe: SubscribeSettings
  invite: InviteSettings
  server: ServerSettings
  email: EmailSettings
  telegram: TelegramSettings
  app: AppSettings
  appearance: AppearanceSettings
  backup: BackupSettings
}

export type SettingsGroup = keyof Settings

// 随设置返回的服务器情况，不能修改
export interface ServerInfo {
  // 页面由后端提供，后台路径、域名限制和外部来源才能生效
  hosted: boolean
  // 服务器设置了备份目录
  backup_available: boolean
  // 带有服务器的时区，如 2026-12-23T08:00:00+08:00
  server_time: string
}

export const settingsApi = {
  get: (signal: AbortSignal) =>
    client.get<Settings & ServerInfo>("/settings", signal),

  // 没有提交的字段保持不变，返回规范化后的整组设置
  save: <Group extends SettingsGroup>(
    group: Group,
    settings: Partial<Settings[Group]>
  ) => client.put<Settings[Group]>(`/settings/${group}`, settings),
}
