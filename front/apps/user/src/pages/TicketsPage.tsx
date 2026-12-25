import { Button, buttonVariants } from "@goboard/shared/components/button"
import { FormModal } from "@goboard/shared/components/dialog"
import { EmptyState } from "@goboard/shared/components/empty-state"
import {
  InputField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import {
  MAX_TICKET_CONTENT,
  ticketLevels,
  TicketNumber,
  TicketStatusBadge,
  type TicketLevel,
} from "@goboard/shared/components/ticket"
import { Badge } from "@goboard/shared/components/status-badge"
import { useKeptFocus } from "@goboard/shared/hooks/use-kept-focus"
import { useListParams } from "@goboard/shared/hooks/use-list-params"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"
import { Link, useNavigate } from "react-router"

import { ticketsApi, type OwnTicket } from "../api/tickets"
import { CloseTicketDialog } from "./CloseTicketDialog"

export function TicketsPage() {
  const { page, setPage } = useListParams()
  const tickets = useQuery(
    (signal) => ticketsApi.list(page, signal),
    String(page)
  )
  const [creating, setCreating] = useState(false)
  const [closing, setClosing] = useState<OwnTicket>()
  useAutoRefresh(tickets, creating || closing !== undefined)
  const list = useKeptFocus()
  const navigate = useNavigate()
  // 有未关闭的工单时不能新建，因此它一定是最新的一个
  const open = tickets.data?.items.find(({ status }) => status === "open")

  return (
    <>
      <PageHeader title={t("工单")}>
        {open ? (
          <Link to={`/tickets/${open.id}`} className={buttonVariants()}>
            {t("查看进行中的工单")}
          </Link>
        ) : (
          tickets.data &&
          page.page === 1 && (
            <Button onClick={() => setCreating(true)}>{t("新建工单")}</Button>
          )
        )}
      </PageHeader>
      <QueryView query={tickets}>
        {({ items, total }) => (
          <>
            {items.length === 0 ? (
              <EmptyState>{t("暂无工单")}</EmptyState>
            ) : (
              <div {...list}>
                <ul className="grid gap-3">
                  {items.map((ticket) => (
                    <li
                      key={ticket.id}
                      data-row
                      className="flex min-w-0 flex-col rounded-xl bg-card ring-1 ring-foreground/10 sm:flex-row sm:items-center"
                    >
                      <Link
                        to={`/tickets/${ticket.id}`}
                        className="grid min-w-0 flex-1 gap-2 rounded-xl p-4 text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/60"
                      >
                        <span className="flex items-start justify-between gap-3">
                          <bdi className="min-w-0 text-base font-medium wrap-anywhere">
                            {ticket.subject}
                          </bdi>
                          <span className="flex shrink-0 flex-wrap justify-end gap-2">
                            {ticket.unread && (
                              <Badge tone="danger">{t("新回复")}</Badge>
                            )}
                            <TicketStatusBadge ticket={ticket} />
                          </span>
                        </span>
                        <span className="flex flex-wrap gap-x-4 gap-y-1 text-muted-foreground">
                          <TicketNumber id={ticket.id} />
                          <span>
                            {t("级别")} {t(ticketLevels[ticket.level])}
                          </span>
                          <span>
                            {t("最近消息")}{" "}
                            <DateTimeText iso={ticket.last_message_at} />
                          </span>
                          <span>
                            {t("创建时间")}{" "}
                            <DateTimeText iso={ticket.created_at} />
                          </span>
                        </span>
                      </Link>
                      {ticket.status === "open" && (
                        <Button
                          variant="outline"
                          className="mx-4 mb-4 sm:ms-0 sm:mt-4"
                          aria-label={t("关闭 {{name}}", {
                            name: ticket.subject,
                          })}
                          onClick={() => setClosing(ticket)}
                        >
                          {t("关闭")}
                        </Button>
                      )}
                    </li>
                  ))}
                </ul>
              </div>
            )}
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {creating && (
        <FormModal
          title={t("新建工单")}
          submitLabel={t("提交")}
          onClose={() => setCreating(false)}
          onSubmit={async (values) => {
            const { id } = await ticketsApi.create({
              subject: values.text("subject"),
              level: values.text("level") as TicketLevel,
              content: values.text("content"),
            })
            void navigate(`/tickets/${id}`)
          }}
        >
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("主题")}
            name="subject"
            required
            maxLength={120}
            autoComplete="off"
          />
          <SelectField
            fieldClassName="sm:col-span-2"
            label={t("级别")}
            name="level"
            defaultValue="medium"
          >
            {Object.entries(ticketLevels).map(([value, label]) => (
              <option key={value} value={value}>
                {t(label)}
              </option>
            ))}
          </SelectField>
          <TextareaField
            fieldClassName="sm:col-span-2"
            label={t("内容")}
            name="content"
            required
            rows={8}
            maxLength={MAX_TICKET_CONTENT}
          />
        </FormModal>
      )}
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
