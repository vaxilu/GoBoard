import { useState, type KeyboardEvent, type PointerEvent } from "react"
import { cn } from "cn"

import { I18n, t } from "../lib/i18n"
import { Axis } from "../lib/money"
import { Card, CardContent, CardHeader, CardTitle } from "./card"

export interface Series {
  name: string
  // 与 points 一一对应，null 表示没有数据
  values: (number | null)[]
  // 只在读数和数据表中显示，不画到图上，用于与其他序列量级不同的数据
  readingOnly?: boolean
}

export interface ChartPoint {
  // 完整名称，如“2026/01/31”
  label: string
  // 横轴刻度，如“01/31”
  tick: string
}

// 颜色按序列在 series 中的位置固定，隐藏其他序列时不变
const colors = ["bg-chart-1", "bg-chart-2", "bg-chart-3", "bg-chart-4"]
const strokes = [
  "stroke-chart-1",
  "stroke-chart-2",
  "stroke-chart-3",
  "stroke-chart-4",
]

// 同一单位的 1 到 4 个序列。bar 为堆叠柱，适合可以相加的量；line 为折线，适合比较走势
export function SeriesChart({
  title,
  summary,
  label,
  empty,
  kind,
  points,
  series,
  format = (value) => I18n.number(value),
  axis = Axis.decimal,
}: {
  title: string
  // 标题下的合计等说明
  summary?: string
  // 图表的无障碍名称，说明横轴是什么，如“按日期查看流量”
  label: string
  empty: string
  kind: "bar" | "line"
  points: ChartPoint[]
  series: Series[]
  format?: (value: number) => string
  // 由最大值计算刻度
  axis?: (max: number) => number[]
}) {
  const [chosen, setChosen] = useState<number>()
  const [hidden, setHidden] = useState<ReadonlySet<number>>(new Set())

  const last = points.length - 1
  const selected = Math.min(chosen ?? last, last)
  const plotted = series
    .map((item, index) => ({ ...item, index }))
    .filter(({ readingOnly }) => !readingOnly)
  const visible = plotted.filter(({ index }) => !hidden.has(index))
  const read = (value: number | null | undefined) =>
    value == null ? "—" : format(value)

  if (!plotted.some(({ values }) => values.some((value) => value))) {
    return (
      <Card>
        <ChartHeader title={title} />
        <CardContent className="py-8 text-center text-muted-foreground">
          {empty}
        </CardContent>
      </Card>
    )
  }

  const max = Math.max(
    ...points.map((_, point) => {
      const values = visible.map(({ values }) => values[point] ?? 0)
      return kind === "bar"
        ? values.reduce((sum, value) => sum + value, 0)
        : Math.max(...values)
    })
  )
  // 选中的序列全为零时仍需要一个非零的顶部
  const ticks = max > 0 ? axis(max) : [0]
  const top = ticks.at(-1) || 1
  const height = (value: number) => `${(value / top) * 100}%`
  const current = points[selected]!
  const tickLabels = ticks.map(format)
  const longest = tickLabels.reduce((a, b) => (b.length > a.length ? b : a))
  const marks = [
    ...new Set([0, 1, 2, 3].map((part) => Math.round((part / 3) * last))),
  ]

  function toggle(index: number) {
    const next = new Set(hidden)
    if (!next.delete(index)) next.add(index)
    setHidden(next)
  }

  function handlePointer(event: PointerEvent<HTMLDivElement>) {
    const { left, width } = event.currentTarget.getBoundingClientRect()
    const index = Math.floor(((event.clientX - left) / width) * points.length)
    setChosen(Math.min(last, Math.max(0, index)))
  }

  function handleKey(event: KeyboardEvent) {
    const target = {
      ArrowLeft: selected - 1,
      ArrowDown: selected - 1,
      ArrowRight: selected + 1,
      ArrowUp: selected + 1,
      Home: 0,
      End: last,
    }[event.key]
    if (target === undefined) return
    event.preventDefault()
    setChosen(Math.min(last, Math.max(0, target)))
  }

  return (
    <Card>
      <ChartHeader title={title} summary={summary} />
      <CardContent className="grid gap-4">
        <div className="flex min-h-10 flex-wrap items-center gap-x-4 gap-y-1 tabular-nums">
          <span className="font-medium max-sm:w-full">{current.label}</span>
          {series.map(({ name, values, readingOnly }, index) => {
            const reading = (
              <>
                <span className="text-muted-foreground">{name}</span>
                <span className="font-medium">{read(values[selected])}</span>
              </>
            )
            if (readingOnly || plotted.length === 1) {
              return (
                <span key={index} className="flex items-center gap-1.5">
                  {reading}
                </span>
              )
            }
            const shown = !hidden.has(index)
            return (
              <button
                key={index}
                type="button"
                aria-pressed={shown}
                title={shown ? t("点击隐藏") : t("点击显示")}
                // 至少保留一个序列
                disabled={shown && visible.length === 1}
                className="-mx-1 flex min-h-11 items-center gap-1.5 rounded-md px-1 outline-none focus-visible:ring-3 focus-visible:ring-ring/60 aria-[pressed=false]:line-through compact:min-h-8"
                onClick={() => toggle(index)}
              >
                <span
                  className={cn(
                    kind === "bar" ? "size-2.5 rounded-xs" : "h-0.5 w-4",
                    shown ? colors[index] : "bg-muted-foreground/40"
                  )}
                />
                {reading}
              </button>
            )
          })}
        </div>

        {/* 时间轴始终从左到右 */}
        <div
          dir="ltr"
          className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 gap-y-2 text-xs text-muted-foreground tabular-nums"
        >
          <div aria-hidden className="relative text-right">
            <span className="invisible block h-0 whitespace-nowrap">
              {longest}
            </span>
            {ticks.map((tick, index) => (
              <span
                key={tick}
                className="absolute right-0 translate-y-1/2 whitespace-nowrap"
                style={{ bottom: height(tick) }}
              >
                {tickLabels[index]}
              </span>
            ))}
          </div>
          <div
            role="slider"
            tabIndex={0}
            aria-label={label}
            aria-valuemin={1}
            aria-valuemax={points.length}
            aria-valuenow={selected + 1}
            aria-valuetext={[
              current.label,
              ...series.map(
                ({ name, values }) => `${name} ${read(values[selected])}`
              ),
            ].join(", ")}
            className="relative h-44 min-w-0 touch-pan-y rounded-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/60 lg:h-56"
            onPointerMove={handlePointer}
            onPointerDown={handlePointer}
            onKeyDown={handleKey}
          >
            {ticks.map((tick) => (
              <div
                key={tick}
                className="absolute inset-x-0 border-t"
                style={{ bottom: height(tick) }}
              />
            ))}
            {kind === "bar" ? (
              <Bars
                count={points.length}
                selected={selected}
                series={visible}
                height={height}
              />
            ) : (
              <Lines
                count={points.length}
                selected={selected}
                series={visible}
                top={top}
              />
            )}
          </div>
          <div aria-hidden className="col-start-2 flex justify-between">
            {marks.map((index) => (
              <span key={index}>{points[index]!.tick}</span>
            ))}
          </div>
        </div>

        <details>
          <summary className="flex min-h-11 items-center text-muted-foreground underline underline-offset-4 compact:min-h-9">
            {t("查看数据")}
          </summary>
          <div tabIndex={0} className="mt-2 overflow-x-auto">
            <table className="w-full text-start tabular-nums">
              <thead className="text-muted-foreground">
                <tr>
                  <td />
                  {series.map(({ name }) => (
                    <th key={name} className="py-1.5 ps-3 text-end font-medium">
                      {name}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y">
                {points
                  .map(({ label }, index) => (
                    <tr key={index}>
                      <th scope="row" className="py-1.5 text-start font-normal">
                        {label}
                      </th>
                      {series.map(({ name, values }) => (
                        <td key={name} className="ps-3 text-end">
                          {read(values[index])}
                        </td>
                      ))}
                    </tr>
                  ))
                  .reverse()}
              </tbody>
            </table>
          </div>
        </details>
      </CardContent>
    </Card>
  )
}

function ChartHeader({ title, summary }: { title: string; summary?: string }) {
  return (
    <CardHeader>
      <CardTitle>
        <h2>{title}</h2>
      </CardTitle>
      {summary && <p className="text-muted-foreground">{summary}</p>}
    </CardHeader>
  )
}

interface PlotProps {
  count: number
  selected: number
  series: { index: number; values: (number | null)[] }[]
}

// 第一个序列在最下面，顶端的一段为圆角
function Bars({
  count,
  selected,
  series,
  height,
}: PlotProps & { height: (value: number) => string }) {
  return (
    <div className="relative flex h-full">
      {Array.from({ length: count }, (_, point) => {
        const parts = series.filter(({ values }) => (values[point] ?? 0) > 0)
        return (
          <div
            key={point}
            className={cn(
              "flex h-full min-w-0 flex-1 flex-col-reverse items-center gap-0.5",
              // 柱子很多时间距会占满宽度
              count <= 60 && "px-px",
              point === selected && "bg-foreground/10"
            )}
          >
            {parts.map(({ index, values }, position) => (
              <div
                key={index}
                className={cn(
                  "min-h-0.5 w-full max-w-6",
                  colors[index],
                  position === parts.length - 1 && "rounded-t-[min(4px,30%)]"
                )}
                style={{ height: height(values[point]!) }}
              />
            ))}
          </div>
        )
      })}
    </div>
  )
}

function Lines({ count, selected, series, top }: PlotProps & { top: number }) {
  // 每个点画在自己那一格的中间，与指针定位一致
  const x = (point: number) => ((point + 0.5) / count) * 100
  const y = (value: number) => 100 - (value / top) * 100
  const path = (values: (number | null)[]) =>
    values
      .map((value, point) => {
        if (value === null) return ""
        const start = point === 0 || values[point - 1] === null
        // 前后都没有数据的单个点画成零长度线段，由圆头显示为一个点
        return `${start ? "M" : "L"}${x(point)} ${y(value)}${start ? "h0" : ""}`
      })
      .join("")

  return (
    <>
      <div
        className="absolute inset-y-0 border-s border-foreground/40"
        style={{ left: `${x(selected)}%` }}
      />
      <svg
        aria-hidden
        viewBox="0 0 100 100"
        preserveAspectRatio="none"
        className="absolute inset-0 size-full overflow-visible"
      >
        {series.map(({ index, values }) => (
          <path
            key={index}
            d={path(values)}
            fill="none"
            strokeWidth={2}
            strokeLinecap="round"
            strokeLinejoin="round"
            vectorEffect="non-scaling-stroke"
            className={strokes[index]}
          />
        ))}
      </svg>
      {series.map(({ index, values }) => {
        const value = values[selected]
        return (
          value != null && (
            <span
              key={index}
              className={cn(
                "absolute size-2 -translate-x-1/2 translate-y-1/2 rounded-full ring-2 ring-card",
                colors[index]
              )}
              style={{ left: `${x(selected)}%`, bottom: `${100 - y(value)}%` }}
            />
          )
        )
      })}
    </>
  )
}
