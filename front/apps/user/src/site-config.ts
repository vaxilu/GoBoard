import { createContext, useContext } from "react"

import type { PrivateConfig, SiteConfig } from "./api/site"

export const SiteConfigContext = createContext<SiteConfig | undefined>(
  undefined
)

export const PrivateConfigContext = createContext<PrivateConfig | undefined>(
  undefined
)

// 站点配置，加载完成前或加载失败时为 undefined
export function useSiteConfig(): SiteConfig | undefined {
  return useContext(SiteConfigContext)
}

// 登录后的站点配置，加载完成前或加载失败时为 undefined
export function usePrivateConfig(): PrivateConfig | undefined {
  return useContext(PrivateConfigContext)
}
