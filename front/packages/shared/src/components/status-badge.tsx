import type { ReactNode } from "react"
import { cn } from "cn"

import { msg, t } from "../lib/i18n"

export type Tone = "primary" | "good" | "warning" | "danger" | "neutral"

const tones: Record<Tone, string> = {
  primary: "bg-primary/10 text-primary",
  good: "bg-emerald-100 text-emerald-900 dark:bg-emerald-950 dark:text-emerald-300",
  warning: "bg-amber-100 text-amber-900 dark:bg-amber-950 dark:text-amber-300",
  danger: "bg-red-100 text-red-900 dark:bg-red-950 dark:text-red-300",
  neutral: "bg-muted text-foreground",
}

export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return (
    <span
      className={cn(
        "inline-flex shrink-0 items-center rounded-full px-2 py-0.5 text-xs font-medium whitespace-nowrap",
        tones[tone]
      )}
    >
      {children}
    </span>
  )
}

// 标签内容由管理员填写，过长时换行
export function Tags({ tags }: { tags: string[] }) {
  if (tags.length === 0) return null
  return (
    <span className="flex flex-wrap gap-1 text-xs font-medium">
      {tags.map((tag) => (
        <bdi
          key={tag}
          className="min-w-0 rounded-md bg-muted px-2 py-0.5 wrap-anywhere"
        >
          {tag}
        </bdi>
      ))}
    </span>
  )
}

export type SubscriptionStatus = "active" | "none" | "expired" | "exhausted"

export const statuses: Record<
  SubscriptionStatus | "banned",
  { tone: Tone; label: string }
> = {
  active: { tone: "good", label: msg("正常") },
  none: { tone: "neutral", label: msg("没有套餐") },
  expired: { tone: "warning", label: msg("已过期") },
  exhausted: { tone: "warning", label: msg("流量用尽") },
  banned: { tone: "danger", label: msg("已封禁") },
}

export function StatusBadge({
  status,
  activeTone = "good",
}: {
  status: keyof typeof statuses
  activeTone?: "good" | "primary"
}) {
  const { tone, label } = statuses[status]
  return <Badge tone={status === "active" ? activeTone : tone}>{t(label)}</Badge>
}

export function OnlineBadge({ online }: { online: boolean }) {
  return (
    <Badge tone={online ? "good" : "neutral"}>
      {online ? t("在线") : t("离线")}
    </Badge>
  )
}
