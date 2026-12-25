import { ApiClient } from "@goboard/shared/lib/api-client"
import { DateTime } from "@goboard/shared/lib/date-time"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export interface AdminLog {
  id: number
  admin_id: number
  admin_email: string
  ip: string
  method: string
  route: string
  path: string
  status: number
  // 密钥已遮盖的 JSON，超过 4 KB 会截断，不记录时为空
  request_body: string
  created_at: string
}

export interface AdminLogFilter {
  q: string
  method: string
  admin_id: string
  // 起止日期，均包含在内，为空表示不限
  from: string
  to: string
}

export const adminLogsApi = {
  list: (
    page: Paging,
    { from, to, ...filter }: AdminLogFilter,
    signal: AbortSignal
  ) =>
    client.get<Page<AdminLog>>(
      ApiClient.withQuery("/admin-logs", {
        ...page,
        ...filter,
        from: from && DateTime.dayStart(from),
        to: to && DateTime.dayStart(to, 1),
      }),
      signal
    ),
}
