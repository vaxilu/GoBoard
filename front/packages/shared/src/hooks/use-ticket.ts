import { useRef } from "react"

import type { Ticket, TicketMessage } from "../components/ticket"
import { useAutoRefresh, useQuery, type Query } from "./use-query"

const REFRESH_INTERVAL = 10_000

// 打开一个工单并持续更新。get 的 after 是已有的最后一条消息的 ID，只需返回它之后的消息
export function useTicket<T extends Ticket & { messages: TicketMessage[] }>(
  id: string,
  get: (id: string, after: number, signal: AbortSignal) => Promise<T>
): Query<T> {
  const loaded = useRef<{ id: string; messages: TicketMessage[] }>(undefined)
  const query = useQuery(async (signal) => {
    const known = loaded.current?.id === id ? loaded.current.messages : []
    const ticket = await get(id, known.at(-1)?.id ?? 0, signal)
    const messages = [...known, ...ticket.messages]
    loaded.current = { id, messages }
    return { ...ticket, messages }
  }, id)
  useAutoRefresh(query, false, REFRESH_INTERVAL)
  return query
}
