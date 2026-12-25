import { Menu } from "@base-ui/react/menu"
import { ChevronDown, EllipsisVertical } from "lucide-react"
import { cn } from "cn"

import { Button } from "./button"

export const menuPopupClass =
  "max-h-(--available-height) min-w-44 overflow-y-auto rounded-lg bg-popover p-1 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10 outline-none"

const menuItemClass =
  "flex min-h-11 cursor-pointer items-center gap-2 rounded-md px-3 outline-none data-highlighted:bg-accent compact:min-h-9"

export interface MenuAction {
  label: string
  destructive?: boolean
  onSelect: () => void
}

// 默认只显示图标，showLabel 时显示文字
export function ActionMenu({
  label,
  actions,
  showLabel = false,
}: {
  label: string
  actions: MenuAction[]
  showLabel?: boolean
}) {
  return (
    <Menu.Root>
      <Menu.Trigger
        render={
          showLabel ? (
            <Button variant="outline" size="sm" />
          ) : (
            <Button
              variant="ghost"
              size="icon"
              aria-label={label}
              className="compact:size-8"
            />
          )
        }
      >
        {showLabel ? (
          <>
            {label}
            <ChevronDown />
          </>
        ) : (
          <EllipsisVertical />
        )}
      </Menu.Trigger>
      <Menu.Portal>
        <Menu.Positioner className="z-30" align="end" sideOffset={4}>
          <Menu.Popup className={menuPopupClass}>
            {actions.map(({ label, destructive, onSelect }) => (
              <Menu.Item
                key={label}
                onClick={onSelect}
                className={cn(menuItemClass, destructive && "text-destructive")}
              >
                {label}
              </Menu.Item>
            ))}
          </Menu.Popup>
        </Menu.Positioner>
      </Menu.Portal>
    </Menu.Root>
  )
}
