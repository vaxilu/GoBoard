import type { ReactNode } from "react"

// children 为文字，action 可放“去购买”等按钮
export function EmptyState({
  children,
  action,
}: {
  children: ReactNode
  action?: ReactNode
}) {
  return (
    <div className="grid justify-items-center gap-4 rounded-xl border border-dashed px-4 py-12 text-center text-sm text-muted-foreground">
      <p>{children}</p>
      {action}
    </div>
  )
}
