import type { ReactNode } from "react"
import { Link } from "react-router"

// 横向排行，按 items 的顺序显示，条形长度相对最大值
export function RankList({
  label,
  items,
  format,
}: {
  label: string
  items: {
    id: number | string
    name: string
    value: number
    // 条形下方的补充，如上期数值与变化率
    note?: ReactNode
    // 详情页，没有时不能点击
    to?: string
  }[]
  format: (value: number) => string
}) {
  const max = Math.max(...items.map(({ value }) => value))

  return (
    <ol aria-label={label} className="grid gap-3 text-sm">
      {items.map(({ id, name, value, note, to }) => (
        <li key={id} className="grid grid-cols-1 gap-1.5">
          <div className="flex items-baseline justify-between gap-3">
            {to ? (
              <Link
                to={to}
                title={name}
                className="-my-3 min-w-11 rounded-sm py-3 outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/60 compact:-my-1 compact:py-1"
              >
                <bdi className="block truncate">{name}</bdi>
              </Link>
            ) : (
              <bdi className="min-w-0 truncate" title={name}>
                {name}
              </bdi>
            )}
            <span className="shrink-0 font-medium tabular-nums">
              {format(value)}
            </span>
          </div>
          <div aria-hidden className="h-2">
            <div
              className="h-full min-w-1 rounded-e-sm bg-chart-1"
              style={{ width: `${max > 0 ? (value / max) * 100 : 0}%` }}
            />
          </div>
          {note && <p className="text-xs text-muted-foreground">{note}</p>}
        </li>
      ))}
    </ol>
  )
}
