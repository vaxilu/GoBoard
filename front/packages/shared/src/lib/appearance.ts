export type AppearanceMode = "light" | "dark" | "system"

// 深浅色偏好。样式由 public/appearance.js 应用
export class Appearance {
  private static readonly key = "goboard.appearance"

  static readonly get = (): AppearanceMode => {
    const mode = localStorage.getItem(Appearance.key)
    return mode === "light" || mode === "dark" ? mode : "system"
  }

  static set(mode: AppearanceMode): void {
    localStorage.setItem(Appearance.key, mode)
    window.dispatchEvent(new Event("appearancechange"))
  }

  static readonly subscribe = (listener: () => void): (() => void) => {
    window.addEventListener("storage", listener)
    window.addEventListener("appearancechange", listener)
    return () => {
      window.removeEventListener("storage", listener)
      window.removeEventListener("appearancechange", listener)
    }
  }
}
