import { AlertDialog } from "@base-ui/react/alert-dialog"
import { Dialog } from "@base-ui/react/dialog"
import { X } from "lucide-react"
import {
  useRef,
  useState,
  type ComponentProps,
  type FormEvent,
  type ReactNode,
} from "react"
import { cn } from "cn"

import { useAction } from "../hooks/use-action"
import { useFormLock } from "../hooks/use-form-lock"
import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Button } from "./button"
import { FormError } from "./fields"

const backdropClass = "fixed inset-0 z-40 bg-black/50"

export function Modal({
  title,
  className,
  children,
  onClose,
}: {
  title: string
  className?: string
  children: ReactNode
  onClose: () => void
}) {
  const popup = useRef<HTMLDivElement>(null)

  return (
    <Dialog.Root
      open
      disablePointerDismissal
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <Dialog.Portal>
        <Dialog.Backdrop className={backdropClass} />
        <Dialog.Popup
          ref={popup}
          // 触屏上不聚焦输入框，避免一打开就弹出软键盘
          initialFocus={() =>
            window.matchMedia("(pointer: fine)").matches
              ? (popup.current?.querySelector("input, select, textarea") ??
                null)
              : popup.current
          }
          className={cn(
            "fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-4rem)] w-full max-w-lg -translate-1/2 flex-col rounded-xl bg-popover text-popover-foreground shadow-xl ring-1 ring-foreground/10 outline-none sheet:inset-0 sheet:max-h-none sheet:max-w-none sheet:translate-0 sheet:rounded-none sheet:pt-[env(safe-area-inset-top)] sheet:pr-[env(safe-area-inset-right)] sheet:pb-[env(safe-area-inset-bottom)] sheet:pl-[env(safe-area-inset-left)] sheet:ring-0",
            className
          )}
        >
          <div className="flex shrink-0 items-center justify-between gap-2 border-b py-1.5 ps-4 pe-2">
            <Dialog.Title className="min-w-0 truncate font-heading text-base font-medium">
              {title}
            </Dialog.Title>
            <Dialog.Close
              render={
                <Button variant="ghost" size="icon" aria-label={t("关闭")} />
              }
            >
              <X />
            </Dialog.Close>
          </div>
          {children}
        </Dialog.Popup>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

export function ModalBody({ className, ...props }: ComponentProps<"div">) {
  return (
    <div
      className={cn(
        "min-h-0 flex-1 overflow-y-auto overscroll-contain p-4",
        className
      )}
      {...props}
    />
  )
}

export function FormModal({
  title,
  submitLabel = t("保存"),
  destructive = false,
  className,
  children,
  onSubmit,
  onClose,
}: {
  title: string
  submitLabel?: string
  destructive?: boolean
  className?: string
  children: ReactNode
  onSubmit: (values: FormValues) => Promise<void>
  onClose: () => void
}) {
  const { pending, error, run } = useAction()
  const form = useRef<HTMLFormElement>(null)
  const original = useRef<string>(undefined)
  const [discarding, setDiscarding] = useState(false)
  useFormLock(form, pending)

  function handleClose() {
    if (pending) return
    if (FormValues.snapshot(form.current!) === original.current) onClose()
    else setDiscarding(true)
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    // 从另一个表单中打开时，React 会让提交事件冒泡到外层表单
    event.stopPropagation()
    const values = new FormValues(event.currentTarget)
    void run(() => onSubmit(values))
  }

  return (
    <Modal title={title} className={className} onClose={handleClose}>
      <form
        // 弹窗内容晚于 FormModal 挂载，在表单出现时记录初始内容
        ref={(element) => {
          form.current = element
          if (element) original.current ??= FormValues.snapshot(element)
        }}
        className="flex min-h-0 flex-1 flex-col"
        onSubmit={handleSubmit}
      >
        <ModalBody className="grid content-start gap-4 sm:grid-cols-2">
          {children}
        </ModalBody>
        <div className="grid shrink-0 gap-2 border-t p-3">
          <FormError>{error}</FormError>
          <div className="flex justify-end gap-2">
            <Button variant="outline" disabled={pending} onClick={handleClose}>
              {t("取消")}
            </Button>
            <Button
              type="submit"
              variant={destructive ? "destructive" : "default"}
              focusableWhenDisabled
              disabled={pending}
              className="sheet:flex-1"
            >
              {pending ? t("提交中…") : submitLabel}
            </Button>
          </div>
        </div>
      </form>
      {discarding && (
        <ConfirmDialog
          title={t("有未保存的修改")}
          description={t("关闭后，这些修改不会保留。")}
          confirmLabel={t("放弃修改")}
          onClose={() => setDiscarding(false)}
          onConfirm={async () => onClose()}
        />
      )}
    </Modal>
  )
}

export function ConfirmDialog({
  title,
  description,
  confirmLabel,
  children,
  onConfirm,
  onClose,
}: {
  title: string
  description: string
  confirmLabel: string
  // 随操作一起提交的选项
  children?: ReactNode
  onConfirm: () => Promise<void>
  onClose: () => void
}) {
  const { pending, error, run } = useAction()

  return (
    <AlertDialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !pending) onClose()
      }}
    >
      <AlertDialog.Portal>
        {/* 在弹窗之上再打开时也要遮住下面的弹窗 */}
        <AlertDialog.Backdrop
          forceRender
          className={cn(backdropClass, "z-50")}
        />
        <AlertDialog.Popup className="fixed top-1/2 left-1/2 z-50 grid max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-md -translate-1/2 gap-4 overflow-y-auto rounded-xl bg-popover p-5 text-popover-foreground shadow-xl ring-1 ring-foreground/10 outline-none">
          <div className="grid gap-2">
            <AlertDialog.Title className="font-heading text-base font-medium wrap-anywhere">
              {title}
            </AlertDialog.Title>
            <AlertDialog.Description className="text-sm wrap-anywhere text-muted-foreground">
              {description}
            </AlertDialog.Description>
          </div>
          {children}
          <FormError>{error}</FormError>
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              className="max-sm:flex-1"
              disabled={pending}
              onClick={onClose}
            >
              {t("取消")}
            </Button>
            <Button
              variant="destructive"
              className="max-sm:flex-1"
              disabled={pending}
              onClick={() => void run(onConfirm)}
            >
              {pending ? t("处理中…") : confirmLabel}
            </Button>
          </div>
        </AlertDialog.Popup>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
