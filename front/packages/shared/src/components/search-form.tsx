import { Search } from "lucide-react"
import { useEffect, useRef, type ComponentProps } from "react"

import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Button } from "./button"
import { InputField } from "./fields"

// 按回车或点击按钮后搜索。后退等操作改变 value 时更新输入框，焦点不受影响
export function SearchForm({
  label,
  value,
  maxLength,
  inputMode,
  className,
  landmark = true,
  onSearch,
}: {
  label: string
  value: string
  maxLength?: number
  inputMode?: ComponentProps<"input">["inputMode"]
  className?: string
  // 页面中只有一个主搜索框，作为筛选条件使用时为 false
  landmark?: boolean
  onSearch: (value: string) => void
}) {
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    if (input.current!.value.trim() !== value) input.current!.value = value
  }, [value])

  return (
    <form
      role={landmark ? "search" : undefined}
      className={className}
      onSubmit={(event) => {
        event.preventDefault()
        onSearch(new FormValues(event.currentTarget).text("q"))
        // 收起手机的软键盘，露出结果
        if (window.matchMedia("(pointer: coarse)").matches) {
          input.current!.blur()
        }
      }}
    >
      <div className="flex items-end gap-2">
        <InputField
          ref={input}
          fieldClassName="flex-1"
          label={label}
          name="q"
          type="search"
          inputMode={inputMode}
          autoCapitalize="none"
          enterKeyHint="search"
          maxLength={maxLength}
          defaultValue={value}
        />
        <Button
          type="submit"
          variant="outline"
          size="icon"
          aria-label={t("搜索")}
        >
          <Search />
        </Button>
      </div>
    </form>
  )
}
