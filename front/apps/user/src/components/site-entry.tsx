import { EntryPage } from "@goboard/shared/components/login-form"
import type { ReactNode } from "react"
import { Link } from "react-router"

import { useSiteConfig } from "../site-config"
import { CustomHtml } from "./custom-html"

// 带站点图标和背景的未登录页面
export function SiteEntry({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  const config = useSiteConfig()
  return (
    <EntryPage
      title={title}
      description={config?.description}
      logo={config?.logo_url}
      background={config?.appearance.background_url}
    >
      {children}
      <CustomHtml />
    </EntryPage>
  )
}

export function EntryLinks({ links }: { links: [string, string][] }) {
  return (
    <nav className="mt-2 flex flex-wrap justify-center gap-x-6">
      {links.map(([to, label]) => (
        <Link
          key={to}
          to={to}
          className="flex h-11 items-center text-sm underline underline-offset-4"
        >
          {label}
        </Link>
      ))}
    </nav>
  )
}
