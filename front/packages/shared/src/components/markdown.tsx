import { lazy, Suspense } from "react"

import { Loading } from "./query-view"

const MarkdownContent = lazy(() => import("./markdown-content"))

// 显示 Markdown，其中的 HTML 会先净化。解析与净化库在首次使用时加载
export function Markdown({ children }: { children: string }) {
  return (
    <Suspense fallback={<Loading />}>
      <MarkdownContent>{children}</MarkdownContent>
    </Suspense>
  )
}
