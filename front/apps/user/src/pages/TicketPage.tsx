import { Button, buttonVariants } from "@goboard/shared/components/button"
import { QueryView } from "@goboard/shared/components/query-view"
import { TicketChat, TicketHeader } from "@goboard/shared/components/ticket"
import { useTicket } from "@goboard/shared/hooks/use-ticket"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowLeft } from "lucide-react"
import { useEffect, useEffectEvent, useState } from "react"
import { Link, useOutletContext, useParams } from "react-router"

import { ticketsApi } from "../api/tickets"
import { usePrivateConfig } from "../site-config"
import { CloseTicketDialog } from "./CloseTicketDialog"

export function TicketPage() {
  const { id = "" } = useParams()
  const query = useTicket(id, ticketsApi.get)
  const [closing, setClosing] = useState(false)
  const mustWait = usePrivateConfig()?.ticket_must_wait_reply === true
  const refreshUnread = useEffectEvent(useOutletContext<() => void>())
  const ticket = query.data

  // unread 是读取前的状态，读取后服务器已清除
  useEffect(() => {
    if (ticket?.unread) refreshUnread()
  }, [ticket])

  return (
    <div className="mx-auto max-w-3xl">
      <Link
        to="/tickets"
        className={buttonVariants({
          variant: "ghost",
          className: "-ms-3 mb-2",
        })}
      >
        <ArrowLeft className="rtl:-scale-x-100" />
        {t("工单")}
      </Link>
      {!ticket && <h1 className="sr-only">{t("工单")}</h1>}
      <QueryView query={query}>
        {(ticket) => (
          <>
            <TicketHeader
              key={`header-${ticket.id}`}
              className="border-b pb-3"
              ticket={ticket}
              action={
                <Button variant="outline" onClick={() => setClosing(true)}>
                  {t("关闭工单")}
                </Button>
              }
            />
            <TicketChat
              key={ticket.id}
              messages={ticket.messages}
              admin={false}
              blocked={
                ticket.status === "closed"
                  ? t("工单已关闭")
                  : mustWait && ticket.reply_status === "waiting"
                    ? t("客服回复后可以继续发送")
                    : undefined
              }
              // 手机竖屏时停在底部栏上方
              className="max-sm:bottom-[calc(3.5rem+1px+env(safe-area-inset-bottom))] max-sm:pb-3"
              onSend={async (content) => {
                await ticketsApi.reply(ticket.id, content)
                query.refresh()
              }}
            />
          </>
        )}
      </QueryView>
      {closing && ticket && (
        <CloseTicketDialog
          ticket={ticket}
          onClose={() => setClosing(false)}
          onDone={() => {
            setClosing(false)
            query.refresh()
          }}
        />
      )}
    </div>
  )
}
