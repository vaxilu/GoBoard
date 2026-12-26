import { useEffect, useState, type CSSProperties } from "react"

import { t } from "../lib/i18n"
import { Input } from "./input"

export type ThemeColor = "default" | "blue" | "darkblue" | "black" | "green"

const presets = [
  "#4F46E5", "#2563EB", "#0284C7", "#0D9488", "#059669",
  "#9333EA", "#DB2777", "#EA580C", "#DC2626", "#18181B",
]

const legacy = new Map([
  ["default", "#171717"],
  ["blue", "#1458C4"],
  ["darkblue", "#1C458F"],
  ["green", "#086A47"],
  ["black", "#000000"],
])

export const hexTheme = /^#[0-9a-f]{6}$/i

export function themeStyle(color: string): CSSProperties {
  return hexTheme.test(color) ? ({ "--theme-color": color } as CSSProperties) : {}
}

export function ThemePicker({
  value,
  onChange,
}: {
  value: string
  onChange: (value: string) => void
}) {
  const color = legacy.get(value) ?? value.toUpperCase()
  const [draft, setDraft] = useState<string>()
  useEffect(() => setDraft(undefined), [value])
  const choose = (next: string) => {
    setDraft(undefined)
    onChange(next.toUpperCase())
  }

  return (
    <div className="grid max-w-xs gap-2" dir="ltr">
      <div className="grid grid-cols-5">
        {presets.map((preset) => (
          <button
            key={preset}
            type="button"
            aria-label={preset}
            aria-pressed={color === preset}
            className="grid min-h-11 place-items-center rounded-lg hover:bg-muted aria-pressed:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring"
            onClick={() => choose(preset)}
          >
            <span
              className="size-7 rounded-full in-aria-pressed:ring-2 in-aria-pressed:ring-foreground in-aria-pressed:ring-offset-2"
              style={{ backgroundColor: preset }}
            />
          </button>
        ))}
      </div>
      <div className="flex gap-2">
        <input
          aria-label={t("自定义颜色")}
          type="color"
          value={color}
          onChange={(event) => choose(event.target.value)}
          className="size-11 shrink-0 text-base cursor-pointer rounded-lg border bg-card p-1 compact:h-9"
        />
        <Input
          aria-label={t("颜色代码 (HEX)")}
          autoComplete="off"
          spellCheck={false}
          value={draft ?? color}
          pattern="#?[0-9a-fA-F]{6}"
          required
          onChange={(event) => {
            const text = event.target.value
            const next = text.startsWith("#") ? text : "#" + text
            if (hexTheme.test(next)) choose(next)
            else setDraft(text)
          }}
          aria-invalid={draft !== undefined}
          onKeyDown={(event) => {
            if (event.key === "Escape") setDraft(undefined)
          }}
        />
      </div>
    </div>
  )
}
