import { CircleAlert, CircleCheck, X } from "lucide-react"
import { useSyncExternalStore } from "react"

import { t } from "../lib/i18n"
import { Button } from "./button"

interface Message {
  id: number
  kind: "success" | "error"
  text: string
}

// 操作结果提示。表单内的错误仍显示在表单里，这里用于没有固定位置可显示的结果
export class Toast {
  private static messages: Message[] = []
  private static nextId = 1
  private static readonly listeners = new Set<() => void>()

  static success(text: string): void {
    Toast.show("success", text)
  }

  static error(text: string): void {
    Toast.show("error", text)
  }

  static dismiss(id: number): void {
    Toast.update(Toast.messages.filter((message) => message.id !== id))
  }

  static readonly list = (): Message[] => Toast.messages

  static readonly subscribe = (listener: () => void): (() => void) => {
    Toast.listeners.add(listener)
    return () => Toast.listeners.delete(listener)
  }

  private static show(kind: Message["kind"], text: string): void {
    const id = Toast.nextId++
    Toast.update([...Toast.messages.slice(-2), { id, kind, text }])
    setTimeout(() => Toast.dismiss(id), kind === "success" ? 3000 : 6000)
  }

  private static update(messages: Message[]): void {
    Toast.messages = messages
    for (const listener of Toast.listeners) listener()
  }
}

// 每端在根组件放一个。容器始终存在，读屏软件才会播报新增的内容
export function Toaster() {
  const messages = useSyncExternalStore(Toast.subscribe, Toast.list)

  return (
    <div
      role="status"
      className="pointer-events-none fixed inset-x-4 top-[max(1rem,env(safe-area-inset-top))] z-60 grid justify-items-center gap-2"
    >
      {messages.map(({ id, kind, text }) => (
        <div
          key={id}
          className="pointer-events-auto flex max-w-md items-center gap-2 rounded-lg bg-popover ps-3 text-sm text-popover-foreground shadow-lg ring-1 ring-foreground/10"
        >
          {kind === "success" ? (
            <CircleCheck
              aria-hidden
              className="size-4 shrink-0 text-emerald-700 dark:text-emerald-400"
            />
          ) : (
            <CircleAlert
              aria-hidden
              className="size-4 shrink-0 text-destructive"
            />
          )}
          <span className="min-w-0 py-2 wrap-anywhere">{text}</span>
          <Button
            variant="ghost"
            size="icon"
            aria-label={t("关闭提示")}
            onClick={() => Toast.dismiss(id)}
          >
            <X />
          </Button>
        </div>
      ))}
    </div>
  )
}
