import { Brand } from "@goboard/shared/components/brand"
import { Button } from "@goboard/shared/components/button"
import {
  NavigationDrawer,
  NavigationList,
  PendingCount,
  SkipLink,
} from "@goboard/shared/components/navigation"
import { Preferences } from "@goboard/shared/components/preferences"
import { Loading } from "@goboard/shared/components/query-view"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Ellipsis, FileText, LogOut, Menu, Send } from "lucide-react"
import { Suspense, useEffect, useState } from "react"
import { Link, NavLink, Outlet, useLocation, useNavigate } from "react-router"

import { ticketsApi } from "./api/tickets"
import { CustomHtml } from "./components/custom-html"
import { Crisp } from "./crisp"
import { navigation, type UserNavGroup, type UserNavItem } from "./navigation"
import { usePrivateConfig, useSiteConfig } from "./site-config"

const tabClass =
  "relative flex h-14 min-w-0 flex-col items-center justify-center gap-1 px-1 text-xs text-muted-foreground -outline-offset-2 aria-[current=page]:font-medium aria-[current=page]:text-foreground [&[aria-current=page]_svg]:text-primary"

// 1024px 以上为侧栏；手机竖屏为底部栏加“更多”；介于两者之间用顶栏的菜单按钮打开抽屉
export function Layout() {
  const [open, setOpen] = useState(false)
  const config = useSiteConfig()
  const discussLink = usePrivateConfig()?.telegram_discuss_link
  const { pathname } = useLocation()
  const unread = useQuery((signal) => ticketsApi.unread(signal))
  useAutoRefresh(unread, false)
  const groups: UserNavGroup[] = navigation.map((group) => ({
    ...group,
    items: group.items.map((item) =>
      item.to === "/tickets" ? { ...item, pending: unread.data?.count } : item
    ),
  }))
  const links: UserNavItem[] = []
  if (discussLink)
    links.push({ to: discussLink, label: msg("Telegram 讨论群"), icon: Send })
  if (config?.tos_url)
    links.push({ to: config.tos_url, label: msg("服务条款"), icon: FileText })
  if (links.length > 0) groups.push({ label: msg("其他"), items: links })
  const items = groups.flatMap(({ items }) => items)
  const primary = items.filter(({ primary }) => primary)
  const secondary = items.filter(({ primary }) => !primary)
  // 菜单收起时，在打开它的按钮上显示
  const hidden = (
    <PendingCount
      item={secondary.find(({ pending }) => pending) ?? {}}
      className="absolute start-[calc(50%+0.375rem)] top-1 px-1.5 py-0"
    />
  )

  // 自定义 HTML 随站点配置显示，配置加载后才知道有没有客服
  useEffect(() => {
    const controller = new AbortController()
    // 客服看不到用户信息不影响页面使用
    Crisp.identify(controller.signal).catch(() => {})
    return () => {
      controller.abort()
      Crisp.signOut()
    }
  }, [config])

  return (
    <div className="flex min-h-svh max-lg:flex-col">
      <Background url={config?.appearance.background_url} />
      <SkipLink />
      <aside className="sticky top-0 flex h-svh w-56 shrink-0 flex-col gap-1 border-e bg-sidebar p-3 text-sidebar-foreground max-lg:hidden">
        <Link
          to="/"
          className="flex h-11 max-w-full items-center self-start rounded-sm px-3"
        >
          <Brand name={config?.name} logo={config?.logo_url} />
        </Link>
        <NavigationList groups={groups} />
        <div className="flex gap-1">
          <Account />
        </div>
      </aside>

      <header className="sticky top-0 z-10 border-b bg-background pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)] lg:hidden">
        <div className="flex h-14 items-center gap-1 px-2">
          <Button
            variant="ghost"
            size="icon"
            className="relative max-sm:hidden"
            onClick={() => setOpen(true)}
          >
            <Menu className="size-5" />
            <span className="sr-only">{t("打开菜单")}</span>
            {hidden}
          </Button>
          <Link
            to="/"
            className="me-auto flex h-11 min-w-0 items-center rounded-sm px-2"
          >
            <Brand name={config?.name} logo={config?.logo_url} />
          </Link>
          <Account />
        </div>
      </header>
      <NavigationDrawer
        open={open}
        title={config?.name ?? ""}
        groups={groups}
        onOpenChange={setOpen}
      />

      <main
        id="main"
        tabIndex={-1}
        className="min-w-0 flex-1 py-4 pr-[max(1rem,env(safe-area-inset-right))] pl-[max(1rem,env(safe-area-inset-left))] outline-none lg:p-6"
      >
        <div className="mx-auto max-w-6xl">
          <Suspense fallback={<Loading />}>
            {/* 页面查看新回复后调用，立即更新导航上的数量 */}
            <Outlet context={unread.refresh} />
          </Suspense>
          <CustomHtml />
        </div>
      </main>

      <nav
        aria-label={t("主导航")}
        className="sticky bottom-0 z-10 grid auto-cols-fr grid-flow-col border-t bg-background pb-[env(safe-area-inset-bottom)] sm:hidden"
      >
        {primary.map(({ to, label, icon: Icon }) => (
          <NavLink key={to} to={to} end={to === "/"} className={tabClass}>
            <Icon className="size-5" aria-hidden />
            <span className="max-w-full truncate">{t(label)}</span>
          </NavLink>
        ))}
        {secondary.length > 0 && (
          <button
            type="button"
            className={tabClass}
            aria-current={
              secondary.some(({ to }) => `${pathname}/`.startsWith(`${to}/`))
                ? "page"
                : undefined
            }
            onClick={() => setOpen(true)}
          >
            <Ellipsis className="size-5" aria-hidden />
            <span className="max-w-full truncate">{t("更多")}</span>
            {hidden}
          </button>
        )}
      </nav>
    </div>
  )
}

// 固定在页面后面的背景图。九成不透明的底色保证任何图片上的文字都看得清
function Background({ url }: { url: string | undefined }) {
  if (!url) return null
  return (
    <div
      aria-hidden
      className="fixed inset-0 -z-10 bg-cover bg-center"
      style={{ backgroundImage: `url("${url}")` }}
    >
      <div className="size-full bg-background/90" />
    </div>
  )
}

function Account() {
  const navigate = useNavigate()
  return (
    <>
      <Preferences />
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("退出")}
        title={t("退出")}
        onClick={() => void navigate("/logout")}
      >
        <LogOut className="rtl:-scale-x-100" />
      </Button>
    </>
  )
}
