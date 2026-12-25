import { useLayoutEffect, useMemo, useRef, useState } from "react"
import { createPortal } from "react-dom"

import { t } from "../lib/i18n"
import { SafeHtml } from "../lib/safe-html"
import { CopyButton } from "./copy-button"

// 由 markdown.tsx 按需加载
export default function MarkdownContent({ children }: { children: string }) {
  const container = useRef<HTMLDivElement>(null)
  const fragment = useMemo(() => SafeHtml.fromMarkdown(children), [children])
  const [blocks, setBlocks] = useState<{ slot: Element; text: string }[]>([])

  useLayoutEffect(() => {
    const content = fragment.cloneNode(true) as DocumentFragment
    setBlocks(
      [...content.querySelectorAll("pre")].map((pre) => {
        const text = pre.textContent.trimEnd()
        const slot = document.createElement("div")
        slot.className = "absolute end-1 top-1"
        pre.append(slot)
        return { slot, text }
      })
    )
    container.current?.replaceChildren(content)
  }, [fragment])

  return (
    <>
      <div ref={container} dir="auto" className="markdown" />
      {blocks.map(({ slot, text }, index) =>
        createPortal(
          <CopyButton iconOnly text={text} label={t("复制")} />,
          slot,
          String(index)
        )
      )}
    </>
  )
}
