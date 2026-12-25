import { ListFilter } from "lucide-react"
import { useId, useState, type ReactNode } from "react"
import { cn } from "cn"

import { I18n, t } from "../lib/i18n"
import { Button } from "./button"

// 列表上方的搜索框（SearchForm）与筛选条件。手机上筛选条件收进“筛选”按钮，count 为已使用的条件数
export function ListFilters({
  search,
  count,
  className,
  children,
}: {
  search?: ReactNode
  count: number
  // 宽屏的列宽，如 lg:grid-cols-[minmax(0,24rem)_12rem]
  className?: string
  children: ReactNode
}) {
  const id = useId()
  const [open, setOpen] = useState(false)
  return (
    <div className={cn("mb-4 grid grid-cols-2 gap-3", className)}>
      <div
        className={cn(
          "col-span-2 items-end gap-2 lg:col-span-1 sheet:flex",
          search ? "flex" : "hidden"
        )}
      >
        <div className="min-w-0 flex-1">{search}</div>
        <Button
          variant="outline"
          className="hidden sheet:inline-flex"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpen(!open)}
        >
          <ListFilter />
          {t("筛选")}
          {count > 0 && (
            <span className="rounded-full bg-primary px-1.5 text-xs text-primary-foreground tabular-nums">
              {I18n.number(count)}
            </span>
          )}
        </Button>
      </div>
      <div id={id} className={cn("contents", !open && "sheet:hidden")}>
        {children}
      </div>
    </div>
  )
}
