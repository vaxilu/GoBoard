import {
  createContext,
  useLayoutEffect,
  useSyncExternalStore,
  type ReactNode,
} from "react"

import { Appearance } from "../lib/appearance"
import { hexTheme } from "./theme-color"

export { ThemePicker, themeStyle, type ThemeColor } from "./theme-color"

export const PersonalTheme = createContext<{
  color: string
  custom: boolean
  set: (value?: string) => void
} | null>(null)

// storageKey 与 index.html 中 data-theme-key 一致
export function ThemeProvider({
  color,
  storageKey,
  allowCustom = true,
  children,
}: {
  color: string | undefined
  storageKey: string
  allowCustom?: boolean
  children: ReactNode
}) {
  const key = storageKey + ".custom"
  const preference = useSyncExternalStore(Appearance.subscribe, () =>
    allowCustom ? localStorage.getItem(key) : null
  )
  const custom = preference && hexTheme.test(preference) ? preference : null
  const theme = custom ?? color

  useLayoutEffect(() => {
    if (theme === undefined) return
    const root = document.documentElement
    root.dataset.theme = theme
    root.style.setProperty("--theme-color", hexTheme.test(theme) ? theme : "")
    localStorage.setItem(storageKey, theme)
  }, [theme, storageKey])

  function set(value?: string) {
    if (value) localStorage.setItem(key, value)
    else localStorage.removeItem(key)
    window.dispatchEvent(new Event("appearancechange"))
  }

  return (
    <PersonalTheme
      value={allowCustom && theme ? { color: theme, custom: !!custom, set } : null}
    >
      {children}
    </PersonalTheme>
  )
}
