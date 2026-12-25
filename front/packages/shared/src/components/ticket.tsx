import { Send } from "lucide-react"
import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
  type ReactNode,
} from "react"
import { cn } from "cn"

import { useAction } from "../hooks/use-action"
import { msg, t } from "../lib/i18n"
import { LinkText } from "../lib/link-text"
import { Button } from "./button"
import { controlClass, FormError } from "./fields"
import { DateTimeText } from "./page"
import { Badge } from "./status-badge"

export type TicketLevel = "low" | "medium" | "high"

export interface Ticket {
  id: number
  subject: string
  level: TicketLevel
  status: "open" | "closed"
  // 最后一条消息来自用户时为 waiting，来自客服时为 replied
  reply_status: "waiting" | "replied"
  created_at: string
  last_message_at: string
}

export interface TicketMessage {
  id: number
  from_admin: boolean
  content: string
  created_at: string
}

// 与后端的限制一致
export const MAX_TICKET_CONTENT = 5000

export const ticketLevels: Record<TicketLevel, string> = {
  low: msg("低"),
  medium: msg("中"),
  high: msg("高"),
}

export function TicketLevelBadge({ level }: { level: TicketLevel }) {
  return (
    <Badge tone={level === "high" ? "danger" : "neutral"}>
      {t(ticketLevels[level])}
    </Badge>
  )
}

export function TicketStatusBadge({
  ticket: { status, reply_status },
}: {
  ticket: Pick<Ticket, "status" | "reply_status">
}) {
  if (status === "closed") return <Badge tone="neutral">{t("已关闭")}</Badge>
  return reply_status === "waiting" ? (
    <Badge tone="warning">{t("待回复")}</Badge>
  ) : (
    <Badge tone="good">{t("已回复")}</Badge>
  )
}

// 工单的主题与状态。action 是未关闭时显示的操作，工单关闭后它随之消失，此时焦点移到主题
export function TicketHeader({
  ticket,
  action,
  className,
}: {
  ticket: Ticket
  action: ReactNode
  className?: string
}) {
  const heading = useRef<HTMLHeadingElement>(null)
  const closed = ticket.status === "closed"
  const wasClosed = useRef(closed)

  useLayoutEffect(() => {
    if (
      closed &&
      !wasClosed.current &&
      document.activeElement === document.body
    ) {
      heading.current?.focus({ preventScroll: true })
    }
    wasClosed.current = closed
  }, [closed])

  return (
    <div
      className={cn(
        "flex flex-wrap items-start justify-between gap-3",
        className
      )}
    >
      <div className="grid min-w-0 gap-2">
        <h1
          ref={heading}
          tabIndex={-1}
          dir="auto"
          className="text-xl font-semibold wrap-anywhere outline-none"
        >
          {ticket.subject}
        </h1>
        <div className="flex flex-wrap items-center gap-2">
          <TicketNumber id={ticket.id} />
          <TicketStatusBadge ticket={ticket} />
          <TicketLevelBadge level={ticket.level} />
        </div>
      </div>
      {!closed && action}
    </div>
  )
}

export function TicketNumber({ id }: { id: number }) {
  return (
    <span className="text-sm text-muted-foreground tabular-nums">#{id}</span>
  )
}

// 离底部不远时视为停在底部
const NEAR_BOTTOM = 100

function scrollToBottom() {
  window.scrollTo(0, document.documentElement.scrollHeight)
}

// 对话记录和固定在屏幕底部的输入框，admin 表示由客服查看。
// 打开时和自己发送后滚动到最新的消息；其他新消息只在原本就停在底部时跟随。
// blocked 是现在不能发送的原因，已经输入的内容会保留下来供复制。className 可以调整输入框的位置，避开页面自己的底部栏
export function TicketChat({
  messages,
  admin,
  blocked,
  placeholder = t("回复内容"),
  className,
  onSend,
}: {
  messages: TicketMessage[]
  admin: boolean
  blocked?: string
  placeholder?: string
  className?: string
  onSend: (content: string) => Promise<void>
}) {
  const id = useId()
  const [content, setContent] = useState("")
  const { pending, error, run } = useAction()
  const input = useRef<HTMLTextAreaElement>(null)
  const height = useRef(0)
  const sent = useRef(false)
  const atBottom = useRef(false)
  const empty = content.trim() === ""
  // 不能发送又没有草稿时，用提示代替输入框
  const replaced = blocked !== undefined && empty
  const notice = useRef<HTMLParagraphElement>(null)
  const hadInput = useRef(false)
  const last = messages.at(-1)?.id

  useLayoutEffect(() => {
    const bottom = window.scrollY + window.innerHeight
    if (sent.current || bottom >= height.current - NEAR_BOTTOM) scrollToBottom()
    sent.current = false
    height.current = document.documentElement.scrollHeight
  }, [last])

  // 输入框变高时不遮住最新的消息
  useLayoutEffect(() => {
    if (atBottom.current) scrollToBottom()
  }, [content])

  // 输入框换成提示时，原本在输入框里的焦点移到提示上
  useLayoutEffect(() => {
    if (
      replaced &&
      hadInput.current &&
      document.activeElement === document.body
    ) {
      notice.current?.focus({ preventScroll: true })
    }
    hadInput.current = !replaced
  }, [replaced])

  function send() {
    if (pending || empty || blocked) return
    void run(async () => {
      try {
        await onSend(content)
        sent.current = true
        setContent("")
      } finally {
        input.current?.focus({ preventScroll: true })
      }
    })
  }

  // 触屏键盘没有 Shift+Enter，回车只换行。输入法选字时的回车不发送，Safari 此时只能用 keyCode 判断
  function handleKey(event: KeyboardEvent) {
    if (
      event.key !== "Enter" ||
      event.shiftKey ||
      event.nativeEvent.isComposing ||
      event.keyCode === 229 ||
      !window.matchMedia("(pointer: fine)").matches
    ) {
      return
    }
    event.preventDefault()
    send()
  }

  return (
    <>
      <Conversation messages={messages} admin={admin} />
      {replaced ? (
        <p
          ref={notice}
          tabIndex={-1}
          role="status"
          className="border-t py-4 text-center text-sm text-muted-foreground outline-none"
        >
          {blocked}
        </p>
      ) : (
        <form
          className={cn(
            "sticky bottom-0 z-5 grid gap-2 border-t bg-background pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]",
            className
          )}
          onSubmit={(event: FormEvent) => {
            event.preventDefault()
            send()
          }}
        >
          <FormError>{error}</FormError>
          {blocked && (
            <p
              id={`${id}-blocked`}
              role="status"
              className="text-sm text-muted-foreground"
            >
              {blocked}
            </p>
          )}
          <div className="flex items-end gap-2">
            <label htmlFor={id} className="sr-only">
              {t("回复内容")}
            </label>
            <textarea
              ref={input}
              id={id}
              rows={1}
              dir="auto"
              placeholder={placeholder}
              maxLength={MAX_TICKET_CONTENT}
              value={content}
              readOnly={pending || blocked !== undefined}
              aria-describedby={blocked && `${id}-blocked`}
              className={cn(
                controlClass,
                "field-sizing-content max-h-[min(10rem,30dvh)] min-h-11 resize-none py-2.5 wrap-anywhere compact:min-h-9 compact:py-1.5"
              )}
              onChange={({ target }) => setContent(target.value)}
              onBeforeInput={() => {
                const { scrollHeight } = document.documentElement
                atBottom.current =
                  window.scrollY + window.innerHeight >=
                  scrollHeight - NEAR_BOTTOM
              }}
              onKeyDown={handleKey}
            />
            <Button
              type="submit"
              size="icon"
              disabled={pending || empty || blocked !== undefined}
              aria-label={t("发送")}
              title={t("发送")}
            >
              <Send className="rtl:-scale-x-100" />
            </Button>
          </div>
        </form>
      )}
    </>
  )
}

function Conversation({
  messages,
  admin,
}: {
  messages: TicketMessage[]
  admin: boolean
}) {
  return (
    <div role="log" aria-label={t("对话")}>
      <ol className="grid gap-4 py-4">
        {messages.map(({ id, from_admin, content, created_at }) => {
          const own = from_admin === admin
          return (
            <li
              key={id}
              className={cn(
                "grid min-w-0 gap-1",
                own ? "justify-items-end ps-8" : "justify-items-start pe-8"
              )}
            >
              <p className="text-xs text-muted-foreground">
                {from_admin
                  ? t("客服")
                  : admin
                    ? t("用户", { context: "sender" })
                    : t("我")}{" "}
                <DateTimeText iso={created_at} />
              </p>
              <p
                dir="auto"
                className={cn(
                  "markdown max-w-prose min-w-0 rounded-xl px-3 py-2 whitespace-pre-wrap",
                  own ? "bg-primary/10" : "bg-card ring-1 ring-foreground/10"
                )}
              >
                {LinkText.parse(content).map(({ text, href }, index) =>
                  href ? (
                    <a
                      key={index}
                      href={href}
                      target="_blank"
                      rel="noopener noreferrer nofollow"
                    >
                      {text}
                    </a>
                  ) : (
                    text
                  )
                )}
              </p>
            </li>
          )
        })}
      </ol>
    </div>
  )
}
