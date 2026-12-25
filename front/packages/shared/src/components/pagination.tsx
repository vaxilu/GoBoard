import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronsLeft,
  ChevronsRight,
  type LucideIcon,
} from "lucide-react"
import { useContext, useEffect, useEffectEvent } from "react"
import { cn } from "cn"

import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Paging } from "../lib/paging"
import { Button } from "./button"
import { controlClass } from "./fields"
import { Input } from "./input"
import { DataCurrent } from "./query-view"

export function Pagination({
  page: paging,
  total,
  onChange,
  label = t("分页"),
}: {
  page: Paging
  total: number
  // 传入 useListParams 或 useState 的 setPage
  onChange: (
    update: (page: Paging) => Paging,
    options?: { replace: boolean }
  ) => void
  // 同一页面有多个分页时用来区分
  label?: string
}) {
  const { page, page_size } = paging
  const pages = paging.pages(total)

  // 删除数据或手工修改地址后，当前页可能已超出范围
  const outside = useContext(DataCurrent) && total > 0 && page > pages
  const goToLast = useEffectEvent(() => go(() => pages, { replace: true }))
  useEffect(() => {
    if (outside) goToLast()
  }, [outside])

  // 连续点击时页面可能还没有重新渲染，next 的参数是最新的页码
  function go(
    next: (page: number) => number,
    options?: { replace: boolean }
  ) {
    onChange(
      (latest) =>
        latest.to(
          Math.min(Math.max(1, next(latest.page)), latest.pages(total))
        ),
      options
    )
  }

  // 条数多于最小的一档时始终显示，每页条数改大后还能改回来
  if (total <= Paging.sizes[0]! && page === 1) return null

  const buttons: [string, LucideIcon, (page: number) => number, boolean][] = [
    [t("第一页"), ChevronsLeft, () => 1, page > 1],
    [t("上一页"), ChevronLeft, (latest) => latest - 1, page > 1],
    [t("下一页"), ChevronRight, (latest) => latest + 1, page < pages],
    [t("最后一页"), ChevronsRight, () => pages, page < pages],
  ]

  return (
    <nav
      aria-label={label}
      className="mt-4 flex flex-wrap items-center justify-center gap-x-4 gap-y-2 text-sm sm:justify-end"
    >
      <span className="text-center tabular-nums max-sm:w-full">
        {t("{{page}} / {{pages}} 页，共 {{total}} 条", { page, pages, total })}
      </span>
      <span className="relative">
        <select
          aria-label={t("每页条数")}
          className={cn(
            controlClass,
            "h-11 w-auto appearance-none pe-9 compact:h-9"
          )}
          value={page_size}
          onChange={({ target }) => {
            const size = Number(target.value)
            onChange((latest) => latest.resize(size), { replace: true })
            Paging.remember(size)
          }}
        >
          {Paging.sizes.map((size) => (
            <option key={size} value={size}>
              {t("每页 {{size}} 条", { size })}
            </option>
          ))}
        </select>
        <ChevronDown
          aria-hidden
          className="pointer-events-none absolute end-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
        />
      </span>
      <span className="flex gap-1">
        {buttons.map(([name, Icon, target, enabled]) => (
          <Button
            key={name}
            variant="outline"
            size="icon"
            aria-label={name}
            title={name}
            // 翻到头时焦点留在按钮上
            focusableWhenDisabled
            disabled={!enabled}
            onClick={() => go(target)}
          >
            <Icon className="rtl:-scale-x-100" />
          </Button>
        ))}
      </span>
      {pages > 1 && (
        <form
          className="flex gap-1 max-sm:hidden"
          onSubmit={(event) => {
            event.preventDefault()
            // 位于其他表单中时，提交事件会冒泡到外层
            event.stopPropagation()
            const form = event.currentTarget
            const target = new FormValues(form).number("page")
            go(() => target)
            form.reset()
          }}
        >
          <Input
            name="page"
            type="number"
            inputMode="numeric"
            enterKeyHint="go"
            aria-label={t("页码")}
            placeholder={t("页码")}
            min={1}
            max={pages}
            required
            className="w-24"
          />
          <Button type="submit" variant="outline">
            {t("跳转")}
          </Button>
        </form>
      )}
      {paging.truncates(total) && (
        <p className="w-full text-center text-muted-foreground sm:text-end">
          {t("后面的内容无法翻到，请用筛选缩小范围")}
        </p>
      )}
    </nav>
  )
}
