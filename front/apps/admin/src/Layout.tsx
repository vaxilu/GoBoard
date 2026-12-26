import { Tooltip } from "@base-ui/react/tooltip"
import { Brand } from "@goboard/shared/components/brand"
import { Button } from "@goboard/shared/components/button"
import {
  NavigationDrawer,
  NavigationList,
  SkipLink,
} from "@goboard/shared/components/navigation"
import { Preferences } from "@goboard/shared/components/preferences"
import { Loading } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import {
  KeyRound,
  LogOut,
  Menu,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
} from "lucide-react"
import {
  Suspense,
  useEffect,
  useEffectEvent,
  useState,
  type ReactElement,
} from "react"
import { NavLink, Outlet, useNavigate } from "react-router"

import { ticketsApi } from "./api/tickets"
import { navigation } from "./navigation"
import { useSiteSettings } from "./site-settings"

const COLLAPSED_KEY = "goboard.sidebar.collapsed"

type CommandPalette = typeof import("./CommandPalette").CommandPalette

export function Layout() {
  const { site } = useSiteSettings()
  const [drawer, setDrawer] = useState(false)
  const [collapsed, setCollapsed] = useState(
    () => localStorage.getItem(COLLAPSED_KEY) === "1"
  )
  // 打开时为已加载的命令面板组件
  const [Palette, setPalette] = useState<CommandPalette>()
  const waiting = useQuery((signal) => ticketsApi.waiting(signal))
  useAutoRefresh(waiting, false)
  const groups = navigation.map((group) => ({
    ...group,
    items: group.items.map((item) =>
      item.to === "/tickets"
        ? { ...item, pending: waiting.data?.count }
        : item
    ),
  }))

  function toggleSidebar() {
    setCollapsed(!collapsed)
    try {
      localStorage.setItem(COLLAPSED_KEY, collapsed ? "" : "1")
    } catch {
      // 浏览器禁止存储或空间已满时，只在刷新前有效
    }
  }

  // 正文宽度随侧栏变化，列表据此重新选择表格或卡片
  useEffect(() => {
    window.dispatchEvent(new Event("resize"))
  }, [collapsed])

  function search() {
    import("./CommandPalette").then(
      ({ CommandPalette }) => setPalette(() => CommandPalette),
      () => Toast.error(t("加载失败，请稍后重试"))
    )
  }

  const handleKey = useEffectEvent((event: KeyboardEvent) => {
    // 俄语等键盘布局的 key 不是拉丁字母，此时按键位判断
    const isK = /^[a-z]$/i.test(event.key)
      ? event.key.toLowerCase() === "k"
      : event.code === "KeyK"
    if (!isK || !(event.metaKey || event.ctrlKey) || event.repeat) return
    event.preventDefault()
    if (Palette) {
      setPalette(undefined)
    } else if (
      drawer ||
      !document.querySelector("[role=dialog], [role=alertdialog]")
    ) {
      setDrawer(false)
      search()
    }
  })

  useEffect(() => {
    const listener = (event: KeyboardEvent) => handleKey(event)
    window.addEventListener("keydown", listener)
    return () => window.removeEventListener("keydown", listener)
  }, [])

  return (
    <div className="min-h-svh lg:flex">
      <SkipLink />
      <aside
        className={`sticky top-0 flex h-svh shrink-0 flex-col gap-1 border-e bg-sidebar p-3 text-sidebar-foreground max-lg:hidden ${collapsed ? "w-17.25" : "w-66 compact:w-56"}`}
      >
        <div className="flex h-11 items-center justify-between gap-1">
          {!collapsed && (
            <Brand className="ps-3" name={site?.name} logo={site?.logo_url} />
          )}
          <Button
            variant="ghost"
            size="icon"
            aria-label={collapsed ? t("展开侧栏") : t("折叠侧栏")}
            title={collapsed ? t("展开侧栏") : t("折叠侧栏")}
            onClick={toggleSidebar}
          >
            {collapsed ? (
              <PanelLeftOpen className="rtl:-scale-x-100" />
            ) : (
              <PanelLeftClose className="rtl:-scale-x-100" />
            )}
          </Button>
        </div>
        {collapsed ? (
          <Tooltip.Provider delay={200}>
            {nameHint(
              <Button
                variant="ghost"
                size="icon"
                aria-label={t("搜索菜单")}
                onClick={search}
              >
                <Search />
              </Button>,
              t("搜索菜单")
            )}
            <NavigationList groups={groups} hint={nameHint} />
          </Tooltip.Provider>
        ) : (
          <>
            <Button
              variant="outline"
              className="mb-1 justify-start px-3 text-muted-foreground compact:px-3"
              onClick={search}
            >
              <Search />
              <span className="flex-1 text-start">{t("搜索菜单")}</span>
              <kbd aria-hidden className="font-sans text-xs">
                {navigator.userAgent.includes("Mac") ? "⌘K" : "Ctrl K"}
              </kbd>
            </Button>
            <NavigationList groups={groups} />
          </>
        )}
        <Account vertical={collapsed} />
      </aside>

      <header className="sticky top-0 z-10 border-b bg-background pt-[env(safe-area-inset-top)] pr-[env(safe-area-inset-right)] pl-[env(safe-area-inset-left)] lg:hidden">
        <div className="flex h-14 items-center gap-1 px-2">
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("打开菜单")}
            onClick={() => setDrawer(true)}
          >
            <Menu className="size-5" />
          </Button>
          <Brand className="flex-1" name={site?.name} logo={site?.logo_url} />
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("搜索菜单")}
            onClick={search}
          >
            <Search className="size-5" />
          </Button>
        </div>
      </header>
      <NavigationDrawer
        open={drawer}
        title={site?.name ?? ""}
        groups={groups}
        footer={<Account onNavigate={() => setDrawer(false)} />}
        onOpenChange={setDrawer}
      />

      <main
        id="main"
        tabIndex={-1}
        className="min-w-0 flex-1 py-4 pr-[max(1rem,env(safe-area-inset-right))] pb-[max(1rem,env(safe-area-inset-bottom))] pl-[max(1rem,env(safe-area-inset-left))] outline-none lg:p-6"
      >
        <div className="mx-auto max-w-[100rem]">
          <Suspense fallback={<Loading />}>
            {/* 页面回复或关闭工单后调用，立即更新导航上的数量 */}
            <Outlet context={waiting.refresh} />
          </Suspense>
        </div>
      </main>

      {Palette && <Palette onClose={() => setPalette(undefined)} />}
    </div>
  )
}

// 鼠标悬停或键盘聚焦时，在折叠的侧栏旁边显示名称
function nameHint(control: ReactElement, name: string) {
  return (
    <Tooltip.Root>
      <Tooltip.Trigger render={control} />
      <Tooltip.Portal>
        <Tooltip.Positioner
          side="inline-end"
          sideOffset={8}
          className="z-50"
        >
          <Tooltip.Popup className="rounded-md bg-foreground px-2 py-1 text-xs text-background">
            {name}
          </Tooltip.Popup>
        </Tooltip.Positioner>
      </Tooltip.Portal>
    </Tooltip.Root>
  )
}

function Account({
  vertical = false,
  onNavigate,
}: {
  vertical?: boolean
  onNavigate?: () => void
}) {
  const navigate = useNavigate()
  return (
    <div className={`flex gap-1 ${vertical ? "flex-col items-center" : ""}`}>
      <Preferences />
      <Button
        nativeButton={false}
        render={<NavLink to="/account" onClick={onNavigate} />}
        role={undefined}
        variant="ghost"
        size="icon"
        className="aria-[current=page]:bg-sidebar-accent"
        aria-label={t("账号安全")}
        title={t("账号安全")}
      >
        <KeyRound />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        aria-label={t("退出")}
        title={t("退出")}
        onClick={() => {
          onNavigate?.()
          void navigate("/logout")
        }}
      >
        <LogOut />
      </Button>
    </div>
  )
}
