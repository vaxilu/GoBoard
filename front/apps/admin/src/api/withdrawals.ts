import type { WithdrawalStatus } from "@goboard/shared/components/withdrawal"
import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export interface Withdrawal {
  id: number
  // 用户删除后为 null
  user_id: number | null
  email: string
  amount: number
  method: string
  account: string
  status: WithdrawalStatus
  note: string
  ticket_id: number
  operator_email: string
  created_at: string
  reviewed_at: string | null
}

export const withdrawalsApi = {
  list: (
    page: Paging,
    filter: { q: string; status: string },
    signal: AbortSignal
  ) =>
    client.get<Page<Withdrawal>>(
      ApiClient.withQuery("/withdrawals", {
        ...page,
        ...filter,
      }),
      signal
    ),

  review: (id: number, action: "approve" | "reject", note: string) =>
    client.post<null>(`/withdrawals/${id}/${action}`, { note }),
}
