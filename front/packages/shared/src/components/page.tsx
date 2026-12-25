import type { ReactNode } from "react"

import { DateTime } from "../lib/date-time"

export function PageHeader({
  title,
  children,
}: {
  title: string
  children?: ReactNode
}) {
  return (
    <div className="mb-4 flex min-h-11 flex-wrap items-center justify-between gap-3">
      <h1 className="min-w-0 text-xl font-semibold wrap-anywhere">{title}</h1>
      {children}
    </div>
  )
}

export function Details({ items }: { items: [string, ReactNode][] }) {
  return (
    <dl className="grid gap-x-6 gap-y-3 text-sm">
      {items.map(([name, value]) => (
        <div
          key={name}
          className="flex items-start justify-between gap-4 has-[label]:items-center has-[dd>a]:items-center"
        >
          <dt className="max-w-1/2 shrink-0 text-muted-foreground">{name}</dt>
          <dd className="min-w-0 text-end wrap-anywhere">{value}</dd>
        </div>
      ))}
    </dl>
  )
}

// 空间不足时只在日期与时间之间换行
export function DateTimeText({ iso }: { iso: string }) {
  return (
    <time dateTime={iso} className="whitespace-normal 2xl:whitespace-nowrap">
      <span className="whitespace-nowrap">{DateTime.formatDate(iso)}</span>{" "}
      <span className="whitespace-nowrap">{DateTime.formatTime(iso)}</span>
    </time>
  )
}
