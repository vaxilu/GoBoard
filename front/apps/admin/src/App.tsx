import { Loading } from "@goboard/shared/components/query-view"
import {
  Logout,
  SignedIn,
  SignedOut,
} from "@goboard/shared/components/session"
import { ThemeProvider } from "@goboard/shared/components/theme-provider"
import { Toaster } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { page } from "@goboard/shared/lib/page"
import { PageIcon } from "@goboard/shared/lib/page-icon"
import { Suspense, useEffect, useSyncExternalStore } from "react"
import { useTranslation } from "react-i18next"
import { Navigate, Route, Routes } from "react-router"

import { auth, tokens } from "./api/client"
import { settingsApi } from "./api/settings"
import { SiteSettingsContext } from "./site-settings"

const Layout = page(() => import("./Layout"), "Layout")
const LoginPage = page(() => import("./pages/LoginPage"), "LoginPage")

// 登录后的页面，每个一行，键为路径
const pages = {
  "/": page(() => import("./pages/OverviewPage"), "OverviewPage"),
  "/users": page(() => import("./pages/UsersPage"), "UsersPage"),
  "/orders": page(() => import("./pages/OrdersPage"), "OrdersPage"),
  "/coupons": page(() => import("./pages/CouponsPage"), "CouponsPage"),
  "/gift-cards": page(() => import("./pages/GiftCardsPage"), "GiftCardsPage"),
  "/users/:id": page(() => import("./pages/UserPage"), "UserPage"),
  "/traffic-resets": page(
    () => import("./pages/TrafficResetsPage"),
    "TrafficResetsPage"
  ),
  "/withdrawals": page(
    () => import("./pages/WithdrawalsPage"),
    "WithdrawalsPage"
  ),
  "/tickets": page(() => import("./pages/TicketsPage"), "TicketsPage"),
  "/tickets/:id": page(() => import("./pages/TicketPage"), "TicketPage"),
  "/notices": page(() => import("./pages/NoticesPage"), "NoticesPage"),
  "/knowledge": page(() => import("./pages/KnowledgePage"), "KnowledgePage"),
  "/plans": page(() => import("./pages/PlansPage"), "PlansPage"),
  "/payments": page(() => import("./pages/PaymentsPage"), "PaymentsPage"),
  "/groups": page(() => import("./pages/GroupsPage"), "GroupsPage"),
  "/servers": page(() => import("./pages/ServersPage"), "ServersPage"),
  "/route-rules": page(
    () => import("./pages/RouteRulesPage"),
    "RouteRulesPage"
  ),
  "/audit-logs": page(() => import("./pages/AuditLogsPage"), "AuditLogsPage"),
  "/settings": page(
    () => import("./pages/settings/SettingsPage"),
    "SettingsPage"
  ),
  "/admin-logs": page(() => import("./pages/AdminLogsPage"), "AdminLogsPage"),
  "/backups": page(() => import("./pages/BackupsPage"), "BackupsPage"),
  "/system": page(() => import("./pages/SystemPage"), "SystemPage"),
  "/subscribe-templates": page(
    () => import("./pages/SubscribeTemplatesPage"),
    "SubscribeTemplatesPage"
  ),
  "/subscribe-templates/:name": page(
    () => import("./pages/SubscribeTemplatePage"),
    "SubscribeTemplatePage"
  ),
  "/mail-templates": page(
    () => import("./pages/MailTemplatesPage"),
    "MailTemplatesPage"
  ),
  "/mail-templates/:name": page(
    () => import("./pages/MailTemplatePage"),
    "MailTemplatePage"
  ),
  "/mail-logs": page(() => import("./pages/MailLogsPage"), "MailLogsPage"),
  "/account": page(() => import("./pages/AccountPage"), "AccountPage"),
}

export function App() {
  // 订阅语言变化，切换后重新渲染整棵树
  const { i18n } = useTranslation()
  const token = useSyncExternalStore(tokens.subscribe, tokens.get)

  const { data: site, reload } = useQuery(
    async (signal) => {
      if (token === null) return undefined
      const { site } = await settingsApi.get(signal)
      Money.symbol = site.currency_symbol
      return site
    },
    token ?? "",
    { retry: true }
  )

  useEffect(() => {
    document.title = site
      ? t("{{name}} 管理后台", { name: site.name })
      : t("管理后台")
    if (site) PageIcon.show(site.logo_url)
  }, [i18n.language, site])

  return (
    <ThemeProvider color="#4F46E5" storageKey="goboard.admin.theme">
      <SiteSettingsContext value={{ site, reload }}>
        <Suspense fallback={<Loading />}>
          <Routes>
            <Route
              path="/login"
              element={
                <SignedOut tokens={tokens}>
                  <LoginPage />
                </SignedOut>
              }
            />
            <Route path="/logout" element={<Logout auth={auth} />} />
            <Route
              element={
                <SignedIn tokens={tokens}>
                  <Layout />
                </SignedIn>
              }
            >
              {Object.entries(pages).map(([path, Page]) => (
                <Route key={path} path={path} element={<Page />} />
              ))}
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </Suspense>
      </SiteSettingsContext>
      <Toaster />
    </ThemeProvider>
  )
}
