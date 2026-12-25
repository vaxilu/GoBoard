import { Button, buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { DateTimeText, Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatusBadge } from "@goboard/shared/components/status-badge"
import { TicketChat, TicketHeader } from "@goboard/shared/components/ticket"
import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { useTicket } from "@goboard/shared/hooks/use-ticket"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { ArrowLeft } from "lucide-react"
import { useRef, useState } from "react"
import { Link, useOutletContext, useParams } from "react-router"

import { newRequestId } from "../api/client"
import { ticketsApi } from "../api/tickets"
import type { User } from "../api/users"
import { CloseTicketDialog } from "./CloseTicketDialog"

export function TicketPage() {
  const { id = "" } = useParams()
  const query = useTicket(id, ticketsApi.get)
  const [closing, setClosing] = useState(false)
  // 发送失败后重试同样的内容时沿用请求 ID，避免重复发送
  const request = useRef({ request_id: "", content: "" })
  const refreshWaiting = useOutletContext<() => void>()

  return (
    <>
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
      {!query.data && <h1 className="sr-only">{t("工单")}</h1>}
      <QueryView query={query}>
        {(ticket) => (
          <div className="grid items-start gap-x-6 gap-y-4 lg:grid-cols-[minmax(0,1fr)_20rem]">
            <TicketHeader
              key={`header-${ticket.id}`}
              className="lg:col-span-2"
              ticket={ticket}
              action={
                <Button variant="outline" onClick={() => setClosing(true)}>
                  {t("关闭工单")}
                </Button>
              }
            />
            <UserSummary user={ticket.user} />
            <div className="min-w-0 border-t">
              <TicketChat
                key={ticket.id}
                messages={ticket.messages}
                admin
                placeholder={
                  ticket.status === "closed"
                    ? t("工单已关闭，仍可补充回复")
                    : undefined
                }
                onSend={async (content) => {
                  if (request.current.content !== content) {
                    request.current = { request_id: newRequestId(), content }
                  }
                  await ticketsApi.reply(ticket.id, request.current)
                  request.current = { request_id: "", content: "" }
                  query.refresh()
                  refreshWaiting()
                }}
              />
            </div>
          </div>
        )}
      </QueryView>
      {closing && query.data && (
        <CloseTicketDialog
          ticket={query.data}
          onClose={() => setClosing(false)}
          onDone={() => {
            setClosing(false)
            query.refresh()
          }}
        />
      )}
    </>
  )
}

function UserSummary({ user }: { user: User }) {
  return (
    <Card
      role="region"
      aria-label={t("用户信息")}
      className="lg:sticky lg:top-6 lg:order-last"
    >
      <CardContent className="grid gap-3">
        <Link
          to={`/users/${user.id}`}
          className="flex min-h-11 items-center font-medium wrap-anywhere underline-offset-4 hover:underline compact:min-h-0"
        >
          <bdi className="min-w-0">{user.email}</bdi>
        </Link>
        <Details
          items={[
            [t("状态"), <StatusBadge status={user.status} />],
            [
              t("套餐", { context: "item" }),
              <bdi>{user.plan_name ?? "—"}</bdi>,
            ],
            [
              t("到期时间"),
              user.plan_id === null ? (
                "—"
              ) : user.expired_at === null ? (
                t("长期有效")
              ) : (
                <DateTimeText iso={user.expired_at} />
              ),
            ],
            [
              t("在线设备"),
              `${I18n.number(user.online_devices)} / ${user.device_limit === null ? t("不限") : I18n.number(user.device_limit)}`,
            ],
            [t("注册时间"), <DateTimeText iso={user.created_at} />],
          ]}
        />
        {user.plan_id !== null && (
          <TrafficMeter
            used={user.upload + user.download}
            limit={user.traffic_limit}
          />
        )}
        <Button
          nativeButton={false}
          render={<Link to={`/users/${user.id}?tab=traffic`} />}
          role={undefined}
          variant="outline"
        >
          {t("流量记录")}
        </Button>
        <Button
          nativeButton={false}
          render={<Link to={`/users/${user.id}?tab=orders`} />}
          role={undefined}
          variant="outline"
        >
          {t("订单记录")}
        </Button>
      </CardContent>
    </Card>
  )
}
