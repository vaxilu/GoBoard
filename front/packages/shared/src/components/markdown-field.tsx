import {
  Bold,
  Code,
  Heading2,
  Image,
  Italic,
  Link,
  List,
  ListOrdered,
  Quote,
  type LucideIcon,
} from "lucide-react"
import { useId, useRef, useState, type ReactNode } from "react"
import { cn } from "cn"

import { msg, t } from "../lib/i18n"
import { Button } from "./button"
import { controlClass } from "./fields"
import { Label } from "./label"
import { Markdown } from "./markdown"

export interface MarkdownTool {
  label: string
  icon: LucideIcon
  before: string
  after?: string
  // 作用于选中的每一行，而不是选中的文字
  line?: boolean
}

const formats: MarkdownTool[] = [
  { label: msg("标题"), icon: Heading2, before: "## ", line: true },
  { label: msg("加粗"), icon: Bold, before: "**", after: "**" },
  { label: msg("斜体"), icon: Italic, before: "*", after: "*" },
  { label: msg("链接"), icon: Link, before: "[", after: "](https://)" },
  { label: msg("图片"), icon: Image, before: "![", after: "](https://)" },
  { label: msg("无序列表"), icon: List, before: "- ", line: true },
  { label: msg("有序列表"), icon: ListOrdered, before: "1. ", line: true },
  { label: msg("引用"), icon: Quote, before: "> ", line: true },
  { label: msg("代码块"), icon: Code, before: "```\n", after: "\n```" },
]

// Markdown 编辑框，用 values.raw(name) 读取
export function MarkdownField({
  label,
  name,
  defaultValue = "",
  required,
  maxLength,
  rows = 12,
  tools = [],
  renderPreview = (body) => <Markdown>{body}</Markdown>,
  fieldClassName,
}: {
  label: string
  name: string
  defaultValue?: string
  required?: boolean
  maxLength?: number
  rows?: number
  // 附加按钮，显示文字，另起一行
  tools?: MarkdownTool[]
  renderPreview?: (body: string) => ReactNode
  fieldClassName?: string
}) {
  const id = useId()
  const textarea = useRef<HTMLTextAreaElement>(null)
  const [preview, setPreview] = useState<string>()

  function apply({ before, after = "", line }: MarkdownTool) {
    const input = textarea.current!
    let { selectionStart: start, selectionEnd: end } = input
    if (line) start = input.value.lastIndexOf("\n", start - 1) + 1
    const text = input.value.slice(start, end)
    const body = line ? text.replaceAll("\n", `\n${before}`) : text

    input.focus()
    input.setSelectionRange(start, end)
    // execCommand 保留浏览器的撤销记录，不可用时直接替换
    const next = before + body + after
    if (!document.execCommand("insertText", false, next)) {
      input.setRangeText(next, start, end, "end")
    }
    const offset = start + before.length
    input.setSelectionRange(offset, offset + body.length)
  }

  return (
    <div className={cn("grid min-w-0 content-start gap-2", fieldClassName)}>
      <div className="flex min-h-11 items-center justify-between gap-2 compact:min-h-8">
        <Label htmlFor={id}>{label}</Label>
        <Button
          size="sm"
          variant="ghost"
          aria-pressed={preview !== undefined}
          onClick={() =>
            setPreview(
              preview === undefined ? textarea.current!.value : undefined
            )
          }
        >
          {preview === undefined ? t("预览") : t("继续编辑")}
        </Button>
      </div>
      {/* 预览时只隐藏编辑框，内容仍随表单提交 */}
      <div hidden={preview !== undefined}>
        <div
          role="group"
          aria-label={t("格式")}
          className="rounded-t-lg border border-b-0 border-input"
        >
          <div className="flex flex-wrap">
            {formats.map((tool) => (
              <Button
                key={tool.label}
                variant="ghost"
                size="icon"
                className="compact:size-8"
                aria-label={t(tool.label)}
                title={t(tool.label)}
                onClick={() => apply(tool)}
              >
                <tool.icon />
              </Button>
            ))}
          </div>
          {tools.length > 0 && (
            <div className="flex flex-wrap border-t border-input">
              {tools.map((tool) => (
                <Button
                  key={tool.label}
                  variant="ghost"
                  size="sm"
                  className="h-auto min-h-11 max-w-full whitespace-normal text-start compact:min-h-8"
                  onClick={() => apply(tool)}
                >
                  <tool.icon />
                  {t(tool.label)}
                </Button>
              ))}
            </div>
          )}
        </div>
        <textarea
          ref={textarea}
          id={id}
          name={name}
          rows={rows}
          required={required}
          maxLength={maxLength}
          defaultValue={defaultValue}
          // 预览时提交了不合要求的内容，切回编辑框才能显示提示
          onInvalid={() => setPreview(undefined)}
          className={cn(
            controlClass,
            "block rounded-t-none py-2 font-mono wrap-anywhere"
          )}
        />
      </div>
      {preview !== undefined && (
        <div className="min-h-40 min-w-0 rounded-lg border border-input p-3">
          {renderPreview(preview)}
        </div>
      )}
    </div>
  )
}
