import { Popover } from "@base-ui/react/popover"
import { Columns3 } from "lucide-react"
import { cn } from "cn"

import { t } from "../lib/i18n"
import { menuPopupClass } from "./action-menu"
import { Button } from "./button"
import { CheckboxField } from "./fields"

// 由 DataList 按需加载
export default function ColumnMenu({
  columns,
  hidden,
  onToggle,
}: {
  columns: { key?: string; header: string }[]
  hidden: string[]
  onToggle: (key: string, visible: boolean) => void
}) {
  return (
    <Popover.Root>
      <Popover.Trigger
        render={
          <Button
            variant="outline"
            size="icon"
            aria-label={t("显示的列")}
            title={t("显示的列")}
          />
        }
      >
        <Columns3 />
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Positioner className="z-30" align="end" sideOffset={4}>
          <Popover.Popup
            aria-label={t("显示的列")}
            className={cn(menuPopupClass, "px-3")}
          >
            {columns.map(({ key, header }) => (
              <CheckboxField
                key={key}
                label={header}
                checked={!hidden.includes(key!)}
                onChange={(event) => onToggle(key!, event.target.checked)}
              />
            ))}
          </Popover.Popup>
        </Popover.Positioner>
      </Popover.Portal>
    </Popover.Root>
  )
}
