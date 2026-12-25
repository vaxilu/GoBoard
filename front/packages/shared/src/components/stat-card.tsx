import { ChevronRight, CircleAlert } from "lucide-react"
import type { ReactNode } from "react"
import { cn } from "cn"
import { Link } from "react-router"

import { Card, CardContent } from "./card"

// 指标卡，放在 <ul> 中。hint 为数字下方的补充，如“较昨日 +5%”；有 to 时整张卡片可以点击；
// attention 用边框和图标提示需要处理
export function StatCard({
  label,
  value,
  total,
  hint,
  to,
  attention = false,
}: {
  label: string
  value: ReactNode
  total?: ReactNode
  hint?: ReactNode
  to?: string
  attention?: boolean
}) {
  return (
    <li className="relative min-w-0">
      <Card
        className={cn(
          "h-full has-[a:hover]:bg-muted/50 has-[a:focus-visible]:ring-3 has-[a:focus-visible]:ring-ring/60",
          attention && "ring-2 ring-primary"
        )}
      >
        <CardContent className="@container grid grid-cols-1 gap-1">
          <p className="text-muted-foreground">
            {to ? (
              <Link
                to={to}
                className="-my-3 flex items-center justify-between gap-1 py-3 outline-none after:absolute after:inset-0"
              >
                {label}
                <ChevronRight
                  aria-hidden
                  className="size-4 shrink-0 rtl:-scale-x-100"
                />
              </Link>
            ) : (
              label
            )}
          </p>
          {/* 卡片较窄时缩小字号，常见的金额能在一行内显示 */}
          <p className="text-[clamp(1rem,13cqi,1.5rem)] leading-8 font-semibold wrap-anywhere">
            {attention && (
              <CircleAlert
                aria-hidden
                className="me-1.5 inline-block size-[1em] align-[-0.125em]"
              />
            )}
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
