import { useLayoutEffect, type RefObject } from "react"

const TEXT = "textarea, input:not([type=checkbox], [type=radio], [type=hidden])"
const CHOICE = "select, button, [type=checkbox], [type=radio]"

// 提交期间不能修改表单。输入框变为只读，其余控件不响应操作，因此焦点不变，读屏软件仍能读到全部内容。
// 展开分区、选择和复制文字不受影响
export function useFormLock(
  form: RefObject<HTMLFormElement | null>,
  locked: boolean
): void {
  useLayoutEffect(() => {
    const element = form.current
    if (!locked || !element) return
    const events = new AbortController()

    // 用原生事件在捕获阶段拦截，字段自己的处理函数不会执行
    const block = (types: string[], handle: (event: Event) => void) => {
      for (const type of types) {
        element.addEventListener(type, handle, {
          capture: true,
          signal: events.signal,
        })
      }
    }
    block(["click"], (event) => {
      if (!(event.target as Element).closest(CHOICE)) return
      event.preventDefault()
      event.stopPropagation()
    })
    // 标签等字段在按键和粘贴时自己修改内容，只读属性拦不住
    block(["keydown", "paste"], (event) => {
      const { key } = event as KeyboardEvent
      if (key !== "Tab" && key !== "Escape") event.stopPropagation()
    })
    // 各系统打开下拉框的方式不同，统一在选择之后改回
    const selected = new Map(
      Array.from(element.querySelectorAll("select"), (select) => [
        select as Element,
        select.selectedIndex,
      ])
    )
    block(["input", "change"], (event) => {
      const index = selected.get(event.target as Element)
      if (index === undefined) return
      event.stopPropagation()
      ;(event.target as HTMLSelectElement).selectedIndex = index
    })

    const texts = Array.from(
      element.querySelectorAll<HTMLInputElement>(TEXT)
    ).filter((input) => !input.readOnly)
    const choices = Array.from(element.querySelectorAll(CHOICE)).filter(
      (control) => !control.hasAttribute("aria-disabled")
    )
    for (const input of texts) input.readOnly = true
    for (const control of choices) control.setAttribute("aria-disabled", "true")

    return () => {
      events.abort()
      for (const input of texts) input.readOnly = false
      for (const control of choices) control.removeAttribute("aria-disabled")
    }
  }, [form, locked])
}
