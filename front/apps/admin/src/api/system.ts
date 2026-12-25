import type { Backup } from "./backups"
import { client } from "./client"

export type ProblemKind =
  | "queue_delayed"
  | "jobs_failed"
  | "task_overdue"
  | "task_failed"
  | "database_busy"
  | "disk_low"
  | "memory_low"
  | "mail_failed"
  | "backup_unavailable"
  | "backup_failed"
  | "backup_unreadable"
  | "backup_stale"
  | "upload_failed"
  | "traffic_queue_down"
  | "traffic_queue_delayed"

export interface Problem {
  kind: ProblemKind
  // 周期任务的名称
  name?: string
  // 失败的数量，或等待的分钟数
  count?: number
}

export interface Space {
  total: number
  available: number
}

// 近 1 小时某类任务的情况，时长单位毫秒
export interface JobKind {
  kind: string
  total: number
  failed: number
  average_wait_ms: number
  average_time_ms: number
  max_time_ms: number
}

export interface QueueStatus {
  pending: number
  running: number
  done_hour: number
  failed_hour: number
  done_day: number
  failed_day: number
  per_minute: number
  // 最早到期的任务已经等待的时间
  delay_seconds: number
  // 执行最久的在前
  kinds: JobKind[]
}

export interface TrafficQueueStatus {
  // 是否配置了流量队列
  enabled: boolean
  connected: boolean
  // 等待入账的上报数量
  messages: number
  // 最早一条上报已经等待的时间
  delay_seconds: number
}

export interface ScheduledTask {
  name: string
  interval_seconds: number
  last_run_at: string | null
  // 为空表示最近一次执行成功
  last_error: string
  overdue: boolean
}

export interface SystemStatus {
  problems: Problem[]
  version: string
  uptime_seconds: number
  database: {
    version: string
    latency_ms: number
    in_use: number
    open: number
    max: number
  }
  // 无法读取时为 null
  disk: Space | null
  memory: Space | null
  process_memory: number
  queue: QueueStatus
  traffic_queue: TrafficQueueStatus
  tasks: ScheduledTask[]
  mail: { configured: boolean; sent_hour: number; failed_hour: number }
  backup: {
    available: boolean
    enabled: boolean
    running_since: string | null
    latest: Backup | null
  }
}

export const systemApi = {
  status: (signal: AbortSignal) => client.get<SystemStatus>("/system", signal),
}
