import type { Ticket, TicketMessage } from "@goboard/shared/components/ticket"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"
import type { User } from "./users"

export interface UserTicket extends Ticket {
  user_id: number
  email: string
  // 用户开始等待客服回复的时间，没有在等待时为 null
  waiting_since: string | null
}

export interface UserTicketDetail extends UserTicket {
  user: User
  messages: TicketMessage[]
}

// 空串表示不限
export interface TicketFilter {
  q: string
  status: string
  reply_status: string
  level: string
  user_id: string
}

export const ticketsApi = {
  // sort 为空串时最近有消息的在前
  list: (
    page: Paging,
    filter: TicketFilter,
    sort: string,
    signal: AbortSignal
  ) =>
    client.get<Page<UserTicket>>(
      ApiClient.withQuery("/tickets", {
        ...page,
        ...filter,
        sort,
      }),
      signal
    ),

  // 等待客服回复的工单数
  waiting: (signal: AbortSignal) =>
    client.get<{ count: number }>("/tickets/waiting", signal),

  // 返回 after 之后的消息
  get: (id: string, after: number, signal: AbortSignal) =>
    client.get<UserTicketDetail>(
      ApiClient.withQuery(`/tickets/${id}`, { after }),
      signal
    ),

  reply: (id: number, input: { request_id: string; content: string }) =>
    client.post<null>(`/tickets/${id}/reply`, input),

  close: (id: number) => client.post<null>(`/tickets/${id}/close`),
}
