import { Autocomplete } from "@base-ui/react/autocomplete"
import { Dialog } from "@base-ui/react/dialog"
import type { NavItem } from "@goboard/shared/components/navigation"
import { t } from "@goboard/shared/lib/i18n"
import { Search } from "lucide-react"
import { useNavigate } from "react-router"

import { navigation } from "./navigation"

interface Command extends NavItem {
  group: string
}

// 按当前语言的菜单名和分组名搜索
export function CommandPalette({ onClose }: { onClose: () => void }) {
  const navigate = useNavigate()
  const commands: Command[] = navigation.flatMap(({ label, items }) =>
    items.map((item) => ({
      ...item,
      label: t(item.label),
      group: label ? t(label) : "",
    }))
  )

  return (
    <Dialog.Root open onOpenChange={(open) => !open && onClose()}>
      <Dialog.Portal>
        <Dialog.Backdrop className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Popup className="fixed inset-x-4 top-[max(1rem,min(12dvh,env(safe-area-inset-top)+12dvh))] z-50 mx-auto flex max-h-[min(26rem,76dvh)] max-w-lg flex-col overflow-hidden rounded-xl bg-popover text-popover-foreground shadow-xl ring-1 ring-foreground/10 outline-none">
          <Dialog.Title className="sr-only">{t("搜索菜单")}</Dialog.Title>
          <Autocomplete.Root
            open
            inline
            autoHighlight="always"
            keepHighlight
            items={commands}
            itemToStringValue={({ label, group }) => `${label} ${group}`}
          >
            <div className="flex shrink-0 items-center gap-2 border-b px-4">
              <Search
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground"
              />
              <Autocomplete.Input
                aria-label={t("搜索菜单")}
                placeholder={t("搜索菜单")}
                className="h-12 min-w-0 flex-1 bg-transparent text-base outline-none placeholder:text-muted-foreground compact:text-sm"
              />
            </div>
            <Autocomplete.Empty className="px-4 py-8 text-center text-sm text-muted-foreground empty:hidden">
              {t("没有匹配的菜单")}
            </Autocomplete.Empty>
            <Autocomplete.List
              aria-label={t("菜单")}
              className="min-h-0 overflow-y-auto overscroll-contain p-1 outline-none data-empty:hidden"
            >
              {(command: Command) => (
                <Autocomplete.Item
                  key={command.to}
                  value={command}
                  className="flex min-h-11 cursor-pointer items-center gap-3 rounded-md px-3 text-sm outline-none data-highlighted:bg-accent compact:min-h-9"
                  onClick={() => {
                    onClose()
                    void navigate(command.to)
                  }}
                >
                  <command.icon className="size-4 shrink-0" aria-hidden />
                  <span className="flex-1">{command.label}</span>
                  <span className="text-xs text-muted-foreground">
                    {command.group}
                  </span>
                </Autocomplete.Item>
              )}
            </Autocomplete.List>
          </Autocomplete.Root>
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
