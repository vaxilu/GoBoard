import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export interface AuditLog {
  id: number
  user_id: number
  email: string
  server_name: string
  rule_name: string
  count: number
  last_at: string
}

export const auditLogsApi = {
  list: (page: Paging, signal: AbortSignal) =>
    client.get<Page<AuditLog>>(
      ApiClient.withQuery("/audit-logs", { ...page }),
      signal
    ),
}
