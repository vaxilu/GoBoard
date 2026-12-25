import { LoaderCircle } from "lucide-react"
import { createContext, type ReactNode } from "react"

import type { Query } from "../hooks/use-query"
import { t } from "../lib/i18n"
import { Button } from "./button"

// 显示的数据是否为当前条件的结果，切换条件后、新结果返回前为 false
export const DataCurrent = createContext(true)

export function QueryView<T>({
  query,
  children,
}: {
  query: Query<T>
  children: (data: T) => ReactNode
}) {
  if (query.error !== undefined && !query.pending) {
    return (
      <div className="grid justify-items-start gap-3 py-4">
        <p role="alert" className="text-sm wrap-anywhere text-destructive">
          {query.error}
        </p>
        <Button variant="outline" onClick={query.reload}>
          {t("重试")}
        </Button>
      </div>
    )
  }
  if (query.data === undefined) return <Loading />
  return (
    <div
      aria-busy={query.pending}
      className="min-w-0 transition-opacity aria-busy:opacity-60"
    >
      <DataCurrent value={query.current}>{children(query.data)}</DataCurrent>
    </div>
  )
}

export function Loading() {
  return (
    <p
      role="status"
      className="flex items-center justify-center gap-2 py-12 text-sm text-muted-foreground"
    >
      <LoaderCircle className="size-4 animate-spin" aria-hidden />
      {t("加载中…")}
    </p>
  )
}
