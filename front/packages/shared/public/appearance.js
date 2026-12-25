// 在首屏绘制前应用深浅色和主题色，避免闪烁。CSP 不允许内联脚本，所以是单独的文件
{
  const root = document.documentElement
  const system = matchMedia("(prefers-color-scheme: dark)")
  const apply = () => {
    const mode = localStorage.getItem("goboard.appearance")
    const dark = mode === "dark" || (mode !== "light" && system.matches)
    root.classList.toggle("dark", dark)
    root.style.colorScheme = dark ? "dark" : "light"
  }
  apply()
  system.addEventListener("change", apply)
  // storage 只在其他标签页触发，本页由 Appearance.set 派发 appearancechange
  addEventListener("storage", apply)
  addEventListener("appearancechange", apply)

  // 主题色来自站点配置，页面里没有写明时先用上次的值，配置加载后由 ThemeProvider 更新
  const { themeKey } = document.currentScript.dataset
  if (themeKey) root.dataset.theme ??= localStorage.getItem(themeKey) ?? "default"
}
