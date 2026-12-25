import { Popover } from "@base-ui/react/popover"
import { ChevronDown } from "lucide-react"
import { useId, useState } from "react"
import { cn } from "cn"

import { t } from "../lib/i18n"
import { menuPopupClass } from "./action-menu"
import { CheckboxField, controlClass } from "./fields"
import { Label } from "./label"

// 可以选择多项的筛选条件，不选表示不限
export function FilterMenu({
  label,
  options,
  value,
  onChange,
}: {
  label: string
  options: [value: string, label: string][]
  value: string[]
  onChange: (value: string[]) => void
}) {
  const id = useId()
  // 网址参数更新有延迟，菜单打开期间以本地状态为准，否则勾选后会先弹回
  const [draft, setDraft] = useState(value)
  const chosen = options.filter(([key]) => value.includes(key))

  return (
    <div className="grid min-w-0 content-start gap-2">
      <Label id={`${id}-label`} htmlFor={id}>
        {label}
      </Label>
      <Popover.Root onOpenChange={(open) => open && setDraft(value)}>
        <Popover.Trigger
          id={id}
          aria-labelledby={`${id}-label ${id}`}
          className={cn(
            controlClass,
            "flex h-11 cursor-pointer items-center justify-between gap-2 text-start compact:h-9"
          )}
        >
          <span className="min-w-0 truncate">
            {chosen.length === 0
              ? t("全部")
              : chosen.map(([, text]) => text).join(" / ")}
          </span>
          <ChevronDown
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
        </Popover.Trigger>
        <Popover.Portal>
          <Popover.Positioner className="z-30" align="start" sideOffset={4}>
            <Popover.Popup
              aria-label={label}
              className={cn(
                menuPopupClass,
                "max-w-(--available-width) min-w-(--anchor-width) px-3"
              )}
            >
              {options.map(([key, text]) => (
                <CheckboxField
                  key={key}
                  label={text}
                  checked={draft.includes(key)}
                  onChange={({ target: { checked } }) => {
                    const next = options
                      .map(([option]) => option)
                      .filter((option) =>
                        option === key ? checked : draft.includes(option)
                      )
                    setDraft(next)
                    onChange(next)
                  }}
                />
              ))}
            </Popover.Popup>
          </Popover.Positioner>
        </Popover.Portal>
      </Popover.Root>
    </div>
  )
}
