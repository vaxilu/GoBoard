import { Check, Copy } from "lucide-react"
import { useState } from "react"

import { msg, t } from "../lib/i18n"
import { Button } from "./button"

type CopyState = "idle" | "copied" | "failed"

const labels: Record<Exclude<CopyState, "idle">, string> = {
  copied: msg("已复制"),
  failed: msg("复制失败，请手动选择"),
}

export function CopyButton({
  text,
  label,
  iconOnly = false,
}: {
  text: string
  label: string
  iconOnly?: boolean
}) {
  const [state, setState] = useState<CopyState>("idle")

  async function copy() {
    try {
      // 非 HTTPS 页面没有 navigator.clipboard，同样按失败处理
      await navigator.clipboard.writeText(text)
      setState("copied")
    } catch {
      setState("failed")
    }
    setTimeout(() => setState("idle"), 2000)
  }

  const shown = state === "idle" ? label : t(labels[state])
  if (iconOnly) {
    return (
      <Button
        variant="ghost"
        size="icon"
        aria-label={shown}
        title={shown}
        onClick={() => void copy()}
      >
        {state === "copied" ? <Check /> : <Copy />}
      </Button>
    )
  }

  return (
    <Button variant="outline" onClick={() => void copy()}>
      {state === "copied" ? <Check /> : <Copy />}
      <span aria-live="polite">{shown}</span>
    </Button>
  )
}
