import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client, type Page } from "./client"

export type JobStatus = "pending" | "running" | "done" | "failed"

export interface Job {
  id: number
  kind: string
  status: JobStatus
  attempts: number
  run_at: string
  last_error: string
  created_at: string
  finished_at: string | null
}

export const jobsApi = {
  list: (page: Paging, status: JobStatus, signal: AbortSignal) =>
    client.get<Page<Job>>(
      ApiClient.withQuery("/jobs", { ...page, status }),
      signal
    ),

  retry: (id: number) => client.post<null>(`/jobs/${id}/retry`),

  delete: (id: number) => client.delete(`/jobs/${id}`),
}
