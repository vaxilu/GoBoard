import { Dialog } from "@base-ui/react/dialog"
import { X, type LucideIcon } from "lucide-react"
import {
  Fragment,
  useEffect,
  useRef,
  type ReactElement,
  type ReactNode,
} from "react"
import { NavLink, useLocation } from "react-router"
import { cn } from "cn"

import { I18n, msg, t } from "../lib/i18n"
import { Button } from "./button"

export interface NavItem {
  // 站内路径，或在新标签页打开的网址
  to: string
  // 用 msg() 标记
  label: string
  icon: LucideIcon
  // 待处理的数量，大于 0 时显示在名称后面；pendingLabel 是读屏时的说明，用 msg() 标记
  pending?: number
  pendingLabel?: string
}

export interface NavGroup {
  // 用 msg() 标记，不写则不显示标题
  label?: string
  items: NavItem[]
}

export function PendingCount({
  item: { pending = 0, pendingLabel = msg("待回复") },
  className,
}: {
  item: Pick<NavItem, "pending" | "pendingLabel">
  className?: string
}) {
  if (pending <= 0) return null
  return (
    <span
      className={cn(
        "rounded-full bg-primary px-2 py-0.5 text-xs font-medium text-primary-foreground tabular-nums",
        className
      )}
    >
      {/* 与前面的名称分开，否则会连读 */}
      <span className="sr-only">, </span>
      {I18n.number(pending)}
      <span className="sr-only"> {t(pendingLabel)}</span>
    </span>
  )
}

// 放在布局最前面，键盘用户可以跳过菜单。正文元素的 id 为 main，并设置 tabIndex={-1}
export function SkipLink() {
  return (
    <a
      href="#main"
      className="fixed start-4 top-4 z-60 flex h-11 items-center rounded-lg bg-primary px-4 text-sm text-primary-foreground not-focus:sr-only"
      onClick={(event) => {
        event.preventDefault()
        document.getElementById("main")?.focus()
      }}
    >
      {t("跳到正文")}
    </a>
  )
}

export function NavigationList({
  groups,
  hint,
  onNavigate,
}: {
  groups: NavGroup[]
  // 设置后只显示图标，由它为链接加上名称提示
  hint?: (link: ReactElement, name: string) => ReactNode
  onNavigate?: () => void
}) {
  const nav = useRef<HTMLElement>(null)
  const { pathname } = useLocation()

  useEffect(() => {
    nav.current
      ?.querySelector("[aria-current=page]")
      ?.scrollIntoView({ block: "nearest" })
  }, [pathname])

  return (
    <nav
      ref={nav}
      aria-label={t("主导航")}
      className={cn(
        "-mx-1 min-h-0 flex-1 overflow-y-auto overscroll-contain p-1",
        hint && "[scrollbar-width:thin]"
      )}
    >
      {groups.map(({ label, items }, index) => (
        <div
          key={index}
          className={cn(
            "grid gap-0.5 not-first:mt-3",
            hint && "not-first:border-t not-first:pt-3"
          )}
        >
          {label && !hint && (
            <p className="px-3 py-1.5 text-xs text-muted-foreground">
              {t(label)}
            </p>
          )}
          {items.map(({ to, label, icon: Icon, ...item }) => {
            const link = (
              <NavLink
                to={to}
                end={to === "/"}
                {...(/^https?:/.test(to) && {
                  target: "_blank",
                  rel: "noreferrer",
                })}
                onClick={onNavigate}
                className={cn(
                  "flex min-h-11 items-center gap-3 rounded-lg px-3 py-1.5 text-sm hover:bg-sidebar-accent aria-[current=page]:bg-sidebar-accent aria-[current=page]:font-medium aria-[current=page]:text-sidebar-accent-foreground compact:min-h-9 [&[aria-current=page]_svg]:text-primary",
                  hint && "relative"
                )}
              >
                <Icon className="size-4 shrink-0" aria-hidden />
                <span className={cn(hint && "sr-only")}>{t(label)}</span>
                <PendingCount
                  item={item}
                  className={cn(
                    "ms-auto",
                    hint && "absolute end-0 top-0 px-1 py-0"
                  )}
                />
              </NavLink>
            )
            return (
              <Fragment key={to}>{hint ? hint(link, t(label)) : link}</Fragment>
            )
          })}
        </div>
      ))}
    </nav>
  )
}

// 窄屏的菜单抽屉，footer 固定在底部
export function NavigationDrawer({
  open,
  title,
  groups,
  footer,
  onOpenChange,
}: {
  open: boolean
  title: string
  groups: NavGroup[]
  footer?: ReactNode
  onOpenChange: (open: boolean) => void
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-black/50 transition-opacity data-ending-style:opacity-0 data-starting-style:opacity-0" />
        <Dialog.Popup className="fixed inset-y-0 start-0 z-50 flex w-72 max-w-[85vw] flex-col gap-1 bg-sidebar pt-[max(0.75rem,env(safe-area-inset-top))] pr-[max(0.75rem,env(safe-area-inset-right))] pb-[max(0.75rem,env(safe-area-inset-bottom))] pl-[max(0.75rem,env(safe-area-inset-left))] text-sidebar-foreground shadow-xl transition-transform outline-none data-ending-style:-translate-x-full data-starting-style:-translate-x-full rtl:data-ending-style:translate-x-full rtl:data-starting-style:translate-x-full">
          <div className="flex items-center justify-between ps-3">
            <Dialog.Title className="truncate font-semibold">
              {title}
            </Dialog.Title>
            <Dialog.Close
              render={
                <Button
                  variant="ghost"
                  size="icon"
                  aria-label={t("关闭菜单")}
                />
              }
            >
              <X />
            </Dialog.Close>
          </div>
          <NavigationList
            groups={groups}
            onNavigate={() => onOpenChange(false)}
          />
          {footer}
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
