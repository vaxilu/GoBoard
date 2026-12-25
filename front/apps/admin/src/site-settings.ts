import { createContext, useContext } from "react"

import type { SiteSettings } from "./api/settings"

// 站点设置，加载完成前或加载失败时 site 为 undefined
export const SiteSettingsContext = createContext<{
  site: SiteSettings | undefined
  reload: () => void
}>({ site: undefined, reload: () => {} })

export function useSiteSettings() {
  return useContext(SiteSettingsContext)
}
