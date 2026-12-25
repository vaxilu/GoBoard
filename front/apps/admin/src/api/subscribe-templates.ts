import { client } from "./client"

export type SubscribeTemplateName =
  "clashmeta" | "clash" | "stash" | "singbox" | "surge" | "surfboard"

export const subscribeTemplateLabels: Record<SubscribeTemplateName, string> = {
  clashmeta: "Clash Meta",
  clash: "Clash",
  stash: "Stash",
  singbox: "sing-box",
  surge: "Surge",
  surfboard: "Surfboard",
}

export interface SubscribeTemplateItem {
  name: SubscribeTemplateName
  customized: boolean
  updated_at: string | null
}

export interface SubscribeTemplate extends SubscribeTemplateItem {
  content: string
  variables: string[]
}

export const subscribeTemplatesApi = {
  list: (signal: AbortSignal) =>
    client.get<SubscribeTemplateItem[]>("/subscribe-templates", signal),

  get: (name: string, signal?: AbortSignal) =>
    client.get<SubscribeTemplate>(`/subscribe-templates/${name}`, signal),

  save: (name: SubscribeTemplateName, content: string) =>
    client.put(`/subscribe-templates/${name}`, { content }),

  restore: (name: SubscribeTemplateName) =>
    client.delete(`/subscribe-templates/${name}`),

  preview: (name: SubscribeTemplateName, content: string) =>
    client.post<{ content: string }>(`/subscribe-templates/${name}/preview`, {
      content,
    }),
}
