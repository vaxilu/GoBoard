import { useLayoutEffect, useRef, type FocusEvent } from "react"

// 列表里获得焦点的按钮随所在的行（删除、换页）或工具条消失时，把焦点交给同一位置的行，
// 没有行时交给容器，避免键盘操作回到页面开头。行用 data-row 标记，返回值用于容器元素
export function useKeptFocus() {
  const container = useRef<HTMLDivElement>(null)
  const last = useRef<{ element: Element; index: number }>(undefined)
  const rows = () => [
    ...(container.current?.querySelectorAll("[data-row]") ?? []),
  ]

  function restore() {
    if (!last.current || last.current.element.isConnected) return
    const { index } = last.current
    last.current = undefined
    if (document.activeElement !== document.body) return
    const row = index < 0 ? undefined : (rows()[index] ?? rows().at(-1))
    const target =
      row?.querySelector<HTMLElement>("button:enabled, a[href], input") ??
      container.current
    target?.focus({ preventScroll: true })
  }

  // 内容变化后可能还要在表格与卡片之间切换，等这一帧排版完再处理
  useLayoutEffect(() => {
    requestAnimationFrame(restore)
  })

  return {
    ref: container,
    tabIndex: -1,
    className: "outline-none",
    onFocus: ({ target }: FocusEvent) => {
      // 弹窗和菜单里的焦点也会按组件层级冒泡到这里
      if (!container.current?.contains(target)) return
      const row = target.closest("[data-row]")
      last.current = { element: target, index: row ? rows().indexOf(row) : -1 }
    },
  }
}
