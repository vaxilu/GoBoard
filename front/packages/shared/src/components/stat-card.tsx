import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

import { Card, CardContent } from "./card"

export function StatCard({
  icon: Icon,
  label,
  value,
  total,
  hint,
}: {
  icon?: LucideIcon
  label: string
  value: ReactNode
  total?: ReactNode
  hint?: ReactNode
}) {
  return (
    <li className="min-w-0">
      <Card className="h-full">
        <CardContent className="@container grid grid-cols-1 gap-1">
          <p className="flex items-center gap-2 text-muted-foreground">
            {Icon && (
              <Icon
                aria-hidden
                className="size-9 shrink-0 rounded-xl bg-primary/10 p-2 text-primary max-sm:hidden"
              />
            )}
            {label}
          </p>
          {/* 卡片较窄时缩小字号，常见的金额能在一行内显示 */}
          <p className="text-[clamp(1rem,13cqi,1.5rem)] leading-8 font-semibold wrap-anywhere">
            {value}
            {total !== undefined && (
              <span className="text-base font-normal text-muted-foreground">
                {" "}
                / {total}
              </span>
            )}
          </p>
          {hint && (
            <p className="wrap-anywhere text-muted-foreground">{hint}</p>
          )}
        </CardContent>
      </Card>
    </li>
  )
}
