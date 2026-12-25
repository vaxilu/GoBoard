import { msg } from "@goboard/shared/lib/i18n"

import { client } from "./client"

export type BackupFailure =
  | "no_program"
  | "disk_full"
  | "interrupted"
  | "dump_failed"
  | "missing"
  | "unrecorded"

export const backupFailures: Record<BackupFailure, string> = {
  no_program: msg("服务器上没有 mysqldump"),
  disk_full: msg("磁盘空间不足"),
  interrupted: msg("备份被中断"),
  dump_failed: msg("导出数据库失败"),
  missing: msg("备份文件已不存在"),
  unrecorded: msg("备份记录已丢失"),
}

// 后端返回的错误说明为中文，列出后才会翻译
export const backupDetails = [
  msg("导出的内容不完整"),
  msg("上传被中断"),
  msg("不允许连接内网地址"),
  msg("找不到存储服务的域名"),
  msg("连接存储服务超时"),
  msg("存储服务拒绝连接"),
  msg("密钥不正确，或没有写入权限"),
  msg("存储桶不存在"),
]

export type BackupUpload = "none" | "running" | "done" | "failed"

export interface Backup {
  name: string
  started_at: string
  finished_at: string
  size: number
  // 为空表示成功
  failure: BackupFailure | ""
  // 程序或存储服务给出的错误信息
  detail: string
  upload: BackupUpload
}

export interface BackupList {
  // 服务器没有设置备份目录时为 false
  available: boolean
  running_since: string | null
  items: Backup[]
}

export const backupsApi = {
  list: (signal: AbortSignal) => client.get<BackupList>("/backups", signal),

  start: () => client.post<null>("/backups"),

  delete: (name: string) => client.delete(`/backups/${name}`),
}
