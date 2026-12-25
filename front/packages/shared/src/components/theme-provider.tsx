import { useEffect, type ReactNode } from "react"

const themeColors = ["default", "blue", "darkblue", "black", "green"] as const

export type ThemeColor = (typeof themeColors)[number]

// color 来自站点配置，加载完成前为 undefined，此时保留上次的颜色。
// storageKey 与 index.html 中 data-theme-key 一致
export function ThemeProvider({
  color,
  storageKey,
  children,
}: {
  color: string | undefined
  storageKey: string
  children: ReactNode
}) {
  useEffect(() => {
    if (color === undefined) return
    const theme = themeColors.find((name) => name === color) ?? "default"
    document.documentElement.dataset.theme = theme
    localStorage.setItem(storageKey, theme)
  }, [color, storageKey])

  return children
}
