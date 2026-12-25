import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import {
  TicketLevelBadge,
  ticketLevels,
  TicketNumber,
  TicketStatusBadge,
} from "@goboard/shared/components/ticket"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"
import { Link } from "react-router"

import { ticketsApi, type UserTicket } from "../api/tickets"
import { useListParams } from "../use-list-params"
import { CloseTicketDialog } from "./CloseTicketDialog"

export function TicketsPage() {
  const { params, page, sort, setPage, setFilter, setSort } = useListParams()
  const order = params.get("sort") ?? ""
  // 默认只看进行中的，地址栏里 all 表示全部
  const status = params.get("status") ?? "open"
  const filter = {
    q: params.get("q") ?? "",
    status: status === "all" ? "" : status,
    reply_status: params.get("reply_status") ?? "",
    level: params.get("level") ?? "",
    user_id: params.get("user_id") ?? "",
  }
  const tickets = useQuery(
    (signal) => ticketsApi.list(page, filter, order, signal),
    JSON.stringify([page, filter, order])
  )
  const [closing, setClosing] = useState<UserTicket>()
  useAutoRefresh(tickets, closing !== undefined)

  return (
    <>
      <PageHeader title={t("工单")} />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_11rem_11rem_11rem]"
        count={
          [status !== "open", filter.reply_status, filter.level].filter(Boolean)
            .length
        }
        search={
          <SearchForm
            label={t("邮箱或主题")}
            value={filter.q}
            onSearch={(text) => setFilter("q", text)}
          />
        }
      >
        <SelectField
          label={t("状态")}
          value={status}
          onChange={({ target }) => setFilter("status", target.value)}
        >
          <option value="open">{t("进行中")}</option>
          <option value="closed">{t("已关闭")}</option>
          <option value="all">{t("全部")}</option>
        </SelectField>
        <SelectField
          label={t("回复状态")}
          value={filter.reply_status}
          onChange={({ target }) => setFilter("reply_status", target.value)}
        >
          <option value="">{t("全部")}</option>
          <option value="waiting">{t("待回复")}</option>
          <option value="replied">{t("已回复")}</option>
        </SelectField>
        <SelectField
          fieldClassName="max-lg:col-span-2"
          label={t("级别")}
          value={filter.level}
          onChange={({ target }) => setFilter("level", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(ticketLevels).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      {filter.user_id && (
        <div className="mb-4 flex flex-wrap items-center gap-3 text-sm">
          <p>{t("仅显示用户 #{{id}} 的工单", { id: filter.user_id })}</p>
          <Button
            variant="outline"
            size="sm"
            onClick={() => setFilter("user_id", "")}
          >
            {t("显示所有用户")}
          </Button>
        </div>
      )}
      <QueryView query={tickets}>
        {({ items, total }) => (
          <>
            <DataList
              name="tickets"
              label={t("工单")}
              rows={items}
              rowKey={(ticket) => ticket.id}
              empty={t("没有符合条件的工单")}
              sort={sort}
              onSort={setSort}
              columns={[
                {
                  header: t("主题"),
                  cell: ({ subject }) => <bdi>{subject}</bdi>,
                },
                {
                  header: t("工单号"),
                  key: "id",
                  cell: ({ id }) => <TicketNumber id={id} />,
                },
                {
                  header: t("用户邮箱"),
                  long: true,
                  cell: ({ email }) => <bdi>{email}</bdi>,
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: (ticket) => <TicketStatusBadge ticket={ticket} />,
                },
                {
                  header: t("等待时间"),
                  key: "waiting",
                  sortable: true,
                  descFirst: true,
                  cell: ({ waiting_since }) =>
                    waiting_since === null
                      ? "—"
                      : DateTime.uptime(
                          Math.max(0, Date.now() - Date.parse(waiting_since)) /
                            1000
                        ),
                },
                {
                  header: t("级别"),
                  key: "level",
                  cell: ({ level }) => <TicketLevelBadge level={level} />,
                },
                {
                  header: t("最近消息"),
                  key: "last_message_at",
                  cell: (ticket) => (
                    <DateTimeText iso={ticket.last_message_at} />
                  ),
                },
                {
                  header: t("创建时间"),
                  key: "created_at",
                  cell: (ticket) => <DateTimeText iso={ticket.created_at} />,
                },
              ]}
              actions={(ticket) => (
                <>
                  <Button
                    nativeButton={false}
                    render={<Link to={`/tickets/${ticket.id}`} />}
                    role={undefined}
                    variant="outline"
                    size="sm"
                    aria-label={t("查看 {{name}}", { name: ticket.subject })}
                  >
                    {t("查看")}
                  </Button>
                  {ticket.status === "open" && (
                    <Button
                      variant="outline"
                      size="sm"
                      aria-label={t("关闭 {{name}}", { name: ticket.subject })}
                      onClick={() => setClosing(ticket)}
                    >
                      {t("关闭")}
                    </Button>
                  )}
                </>
              )}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {closing && (
        <CloseTicketDialog
          ticket={closing}
          onClose={() => setClosing(undefined)}
          onDone={() => {
            setClosing(undefined)
            tickets.refresh()
          }}
        />
      )}
    </>
  )
}
