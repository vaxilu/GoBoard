import { buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Paging } from "@goboard/shared/lib/paging"
import { Link } from "react-router"

import { ticketsApi } from "../api/tickets"

// 首页的工单提示。有未关闭的工单时不能新建，因此最多一个，并且一定是最新的。加载失败时不显示
export function OpenTicketNotice() {
  const { data } = useQuery((signal) => ticketsApi.list(new Paging(1, 1), signal))
  const open = data?.items.filter(({ status }) => status === "open") ?? []
  const [ticket] = open
  if (!ticket) return null
  return (
    <Card>
      <CardContent className="flex flex-wrap items-center justify-between gap-3">
        <p className="min-w-0 wrap-anywhere">
          {ticket.unread
            ? t("客服已回复")
            : t("{{count}} 个工单正在处理中", { count: open.length })}
        </p>
        <Link
          to={`/tickets/${ticket.id}`}
          className={buttonVariants({ variant: "outline" })}
        >
          {t("查看工单")}
        </Link>
      </CardContent>
    </Card>
  )
}
