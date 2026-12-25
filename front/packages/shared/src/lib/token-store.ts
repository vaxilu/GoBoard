export class TokenStore {
  private readonly listeners = new Set<() => void>()
  private readonly key: string

  constructor(key: string) {
    this.key = key
  }

  // get 与 subscribe 会脱离实例传给 useSyncExternalStore，需用箭头函数绑定 this
  readonly get = (): string | null => localStorage.getItem(this.key)

  readonly subscribe = (listener: () => void): (() => void) => {
    this.listeners.add(listener)
    // storage 事件只在其他标签页触发，用于跨标签页同步登录状态
    window.addEventListener("storage", listener)
    return () => {
      this.listeners.delete(listener)
      window.removeEventListener("storage", listener)
    }
  }

  save(token: string): void {
    localStorage.setItem(this.key, token)
    this.notify()
  }

  clear(): void {
    localStorage.removeItem(this.key)
    this.notify()
  }

  private notify(): void {
    for (const listener of this.listeners) listener()
  }
}
