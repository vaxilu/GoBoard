import { ApiClient } from "@goboard/shared/lib/api-client"
import { msg } from "@goboard/shared/lib/i18n"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"
import type { UserScope } from "./users"

export type MailTemplateName =
  | "verify"
  | "notify"
  | "remind_expire"
  | "remind_traffic"
  | "mail_login"
  | "ticket_reply"

export const mailTemplateLabels: Record<MailTemplateName, string> = {
  verify: msg("邮箱验证码"),
  notify: msg("通知"),
  remind_expire: msg("到期提醒"),
  remind_traffic: msg("流量提醒"),
  mail_login: msg("邮件登录"),
  ticket_reply: msg("工单回复"),
}

export interface MailContent {
  subject: string
  content: string
}

export interface MailTemplateItem {
  name: MailTemplateName
  subject: string
  // 是否修改过默认内容
  customized: boolean
  updated_at: string | null
}

export interface MailVariable {
  name: string
  required: boolean
  example: string
}

export interface MailTemplate extends MailTemplateItem {
  content: string
  variables: MailVariable[]
}

export interface MailLog {
  id: number
  email: string
  template: MailTemplateName
  subject: string
  // 发送成功时为空
  error: string
  created_at: string
}

export interface MailLogFilter {
  q: string
  template: string
  status: string
}

export type BroadcastStatus = "sending" | "paused" | "stopped" | "done"

export interface Broadcast {
  id: number
  subject: string
  status: BroadcastStatus
  total: number
  // 已经安排发送的人数
  processed: number
  created_at: string
}

export const mailApi = {
  // 进行中和最近一天内结束的群发
  broadcasts: (signal: AbortSignal) =>
    client.get<Broadcast[]>("/mail/broadcasts", signal),

  // 返回收件人数
  broadcast: (input: UserScope & MailContent & { request_id: string }) =>
    client.post<{ recipients: number }>("/mail/broadcast", input),

  stopBroadcast: (id: number) =>
    client.post<null>(`/mail/broadcasts/${id}/stop`),

  templates: (signal: AbortSignal) =>
    client.get<MailTemplateItem[]>("/mail/templates", signal),

  template: (name: string, signal?: AbortSignal) =>
    client.get<MailTemplate>(`/mail/templates/${name}`, signal),

  save: (name: MailTemplateName, input: MailContent) =>
    client.put<null>(`/mail/templates/${name}`, input),

  restore: (name: MailTemplateName) => client.delete(`/mail/templates/${name}`),

  preview: (name: MailTemplateName, input: MailContent) =>
    client.post<MailContent>(`/mail/templates/${name}/preview`, input),

  // 用示例内容发送已保存的模板
  test: (name: MailTemplateName, email: string) =>
    client.post<null>(`/mail/templates/${name}/test`, { email }),

  logs: (page: Paging, filter: MailLogFilter, signal: AbortSignal) =>
    client.get<Page<MailLog>>(
      ApiClient.withQuery("/mail/logs", {
        ...page,
        ...filter,
      }),
      signal
    ),
}
