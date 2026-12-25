import { useLayoutEffect, useRef } from "react"

import { CustomContent } from "../custom-content"
import { useSiteConfig } from "../site-config"

// 站点设置的自定义 HTML，放在页面内容的最后
export function CustomHtml() {
  const html = useSiteConfig()?.appearance.custom_html
  const place = useRef<HTMLDivElement>(null)
  useLayoutEffect(
    () => (html ? CustomContent.show(html, place.current!) : undefined),
    [html]
  )
  return <div ref={place} className="mt-4 empty:hidden" />
}
