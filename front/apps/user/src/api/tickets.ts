import type {
  Ticket,
  TicketLevel,
  TicketMessage,
} from "@goboard/shared/components/ticket"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface OwnTicket extends Ticket {
  // 有还没有打开看过的客服回复
  unread: boolean
}

export interface TicketDetail extends OwnTicket {
  messages: TicketMessage[]
}

export interface TicketInput {
  subject: string
  level: TicketLevel
  content: string
}

export const ticketsApi = {
  list: (page: Paging, signal: AbortSignal) =>
    client.get<{ items: OwnTicket[]; total: number }>(
      ApiClient.withQuery("/tickets", { ...page }),
      signal
    ),

  // 有新回复的工单数
  unread: (signal: AbortSignal) =>
    client.get<{ count: number }>("/tickets/unread", signal),

  // 返回 after 之后的消息，并标记为已查看
  get: (id: string, after: number, signal: AbortSignal) =>
    client.get<TicketDetail>(
      ApiClient.withQuery(`/tickets/${id}`, { after }),
      signal
    ),

  create: (input: TicketInput) =>
    client.post<{ id: number }>("/tickets", input),

  reply: (id: number, content: string) =>
    client.post<null>(`/tickets/${id}/reply`, { content }),

  close: (id: number) => client.post<null>(`/tickets/${id}/close`),
}
