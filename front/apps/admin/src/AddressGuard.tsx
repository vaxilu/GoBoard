import { ErrorBoundary } from "@goboard/shared/components/error-boundary"
import { t } from "@goboard/shared/lib/i18n"
import { useEffect, useState, type ReactNode } from "react"

import { basePath } from "./base-path"

// 后台路径或域名修改后，其他打开着的标签页不能再加载文件，刷新会进入用户端
export function AddressGuard({ children }: { children: ReactNode }) {
  const [moved, setMoved] = useState(false)

  useEffect(() => {
    const controller = new AbortController()
    const { signal } = controller
    async function check() {
      const { status } = await fetch(`${basePath}appearance.js`, {
        method: "HEAD",
        cache: "no-store",
        signal,
      })
      setMoved(status === 404)
    }
    // 连接失败时无法判断，保持原样
    const listener = () => void check().catch(() => {})
    window.addEventListener("focus", listener, { signal })
    window.addEventListener("vite:preloadError", listener, { signal })
    return () => controller.abort()
  }, [])

  return (
    <>
      {moved && (
        <p
          role="alert"
          className="sticky top-0 z-20 border-b bg-background p-4 text-center font-medium"
        >
          {t("后台地址已修改，请从新地址打开")}
        </p>
      )}
      <ErrorBoundary reloadable={!moved}>{children}</ErrorBoundary>
    </>
  )
}
