import { Tabs as TabsPrimitive } from "@base-ui/react/tabs"
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
} from "react"
import { useSearchParams } from "react-router"
import { cn } from "cn"

export interface Tab {
  // 写入地址栏的值
  value: string
  label: string
  content: () => ReactNode
}

// 当前标签页保存在地址栏的 param 参数，默认为第一个。切换时丢弃其他参数，它们属于原标签页的列表
export function Tabs({
  label,
  tabs,
  param = "tab",
}: {
  label: string
  tabs: [Tab, ...Tab[]]
  param?: string
}) {
  const [params, setParams] = useSearchParams()
  const current =
    tabs.find(({ value }) => value === params.get(param)) ?? tabs[0]

  const list = useRef<HTMLDivElement>(null)
  const [more, setMore] = useState(false)

  // 右侧还有标签页时渐隐，提示可以滚动。从右到左的语言里 scrollLeft 为负数
  function checkMore() {
    const { scrollLeft, scrollWidth, clientWidth } = list.current!
    setMore(scrollWidth - clientWidth - Math.abs(scrollLeft) > 1)
  }

  useLayoutEffect(() => {
    const observer = new ResizeObserver(checkMore)
    observer.observe(list.current!)
    return () => observer.disconnect()
  }, [])

  useEffect(() => {
    list.current
      ?.querySelector("[aria-selected=true]")
      ?.scrollIntoView({ block: "nearest", inline: "nearest" })
  }, [current.value])

  return (
    <TabsPrimitive.Root
      value={current.value}
      onValueChange={(value: string) =>
        setParams(value === tabs[0].value ? {} : { [param]: value })
      }
    >
      <TabsPrimitive.List
        ref={list}
        aria-label={label}
        onScroll={checkMore}
        className={cn(
          "mb-4 flex [scrollbar-width:none] gap-1 overflow-x-auto overflow-y-hidden border-b",
          more &&
            "mask-r-from-[calc(100%-3rem)] rtl:mask-r-from-100% rtl:mask-l-from-[calc(100%-3rem)]"
        )}
      >
        {tabs.map(({ value, label }) => (
          <TabsPrimitive.Tab
            key={value}
            value={value}
            className="min-h-11 shrink-0 cursor-pointer border-b-2 border-transparent px-3 text-sm whitespace-nowrap text-muted-foreground -outline-offset-2 hover:text-foreground aria-selected:border-primary aria-selected:font-medium aria-selected:text-foreground compact:min-h-9"
          >
            {label}
          </TabsPrimitive.Tab>
        ))}
      </TabsPrimitive.List>
      <TabsPrimitive.Panel value={current.value} className="outline-none">
        {current.content()}
      </TabsPrimitive.Panel>
    </TabsPrimitive.Root>
  )
}
