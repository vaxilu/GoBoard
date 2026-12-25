import { X } from "lucide-react"
import {
  useId,
  useRef,
  useState,
  type ClipboardEvent,
  type KeyboardEvent,
} from "react"
import { cn } from "cn"

import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Button } from "./button"
import { controlClass } from "./fields"
import { Label } from "./label"

// 自由输入的多个值，回车、逗号或离开输入框时添加，粘贴多行会拆开。用 values.list(name) 读取
export function TagsField({
  label,
  name,
  defaultValues = [],
  placeholder,
  maxLength,
  fieldClassName,
}: {
  label: string
  name: string
  defaultValues?: string[]
  placeholder?: string
  // 单个值的长度
  maxLength?: number
  fieldClassName?: string
}) {
  const id = useId()
  const [tags, setTags] = useState(defaultValues)
  const [text, setText] = useState("")
  const input = useRef<HTMLInputElement>(null)

  const split = (input: string) =>
    FormValues.splitLines(input.replaceAll(/[,，]/g, "\n"))

  function add(input: string) {
    const added = split(input)
    setTags((tags) => [...new Set([...tags, ...added])])
    setText("")
  }

  function handleKey(event: KeyboardEvent) {
    // 输入法选词时的回车不提交
    if (event.nativeEvent.isComposing) return
    if ((event.key === "Enter" || event.key === ",") && text.trim() !== "") {
      event.preventDefault()
      add(text)
    } else if (event.key === "Backspace" && text === "" && !event.repeat) {
      setTags(tags.slice(0, -1))
    }
  }

  function handlePaste(event: ClipboardEvent) {
    const pasted = event.clipboardData.getData("text")
    if (!/[\n,，]/.test(pasted)) return
    event.preventDefault()
    add(text + pasted)
  }

  return (
    <fieldset
      name={name}
      className={cn("grid min-w-0 content-start gap-2", fieldClassName)}
    >
      <Label htmlFor={id}>{label}</Label>
      <div
        className={cn(
          controlClass,
          "flex flex-wrap items-center gap-1 px-1 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/60"
        )}
      >
        {tags.map((tag) => (
          <span
            key={tag}
            className="my-1 flex max-w-full min-w-0 items-center rounded-md bg-muted ps-2 text-sm"
          >
            <bdi className="min-w-0 wrap-anywhere">{tag}</bdi>
            <Button
              variant="ghost"
              size="icon"
              className="compact:size-7"
              aria-label={t("移除 {{name}}", { name: tag })}
              onClick={(event) => {
                setTags(tags.filter((item) => item !== tag))
                // 按钮随标签消失，用键盘操作时把焦点交给输入框
                if (event.detail === 0) input.current?.focus()
              }}
            >
              <X />
            </Button>
            <input type="hidden" name={name} value={tag} />
          </span>
        ))}
        <input
          ref={input}
          id={id}
          value={text}
          placeholder={tags.length === 0 ? placeholder : undefined}
          maxLength={maxLength}
          autoCapitalize="none"
          autoComplete="off"
          enterKeyHint="done"
          spellCheck={false}
          className="h-11 min-w-24 flex-1 bg-transparent px-2 outline-none placeholder:text-muted-foreground compact:h-8.5"
          onChange={(event) => setText(event.target.value)}
          onKeyDown={handleKey}
          onPaste={handlePaste}
          onBlur={({ target }) => {
            // 提交期间为只读，内容保持与提交的一致
            if (!target.readOnly) add(text)
          }}
        />
        {/* 触屏上点击保存不会离开输入框，还没有成为标签的内容一起提交 */}
        {[...new Set(split(text))]
          .filter((tag) => !tags.includes(tag))
          .map((tag) => (
            <input key={tag} type="hidden" name={name} value={tag} />
          ))}
      </div>
    </fieldset>
  )
}
