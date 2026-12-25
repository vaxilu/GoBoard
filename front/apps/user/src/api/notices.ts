import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Paging } from "@goboard/shared/lib/paging"

import { client } from "./client"

export interface Notice {
  id: number
  title: string
  image_url: string
  tags: string[]
  created_at: string
  updated_at: string
}

export interface NoticeDetail extends Notice {
  content: string
}

export type PopupNotice = Pick<Notice, "id" | "updated_at">

export const noticesApi = {
  list: (page: Paging, signal: AbortSignal) =>
    client.get<{ items: Notice[]; total: number }>(
      ApiClient.withQuery("/notices", { ...page }),
      signal
    ),
  popups: (signal: AbortSignal) =>
    client.get<PopupNotice[]>("/notices/popup", signal),
  get: (id: string | number, signal: AbortSignal) =>
    client.get<NoticeDetail>(`/notices/${id}`, signal),
}

// 看过的弹窗公告，按账号保存在本地。内容更新后视为没有看过
export class SeenNotices {
  private readonly userId: number

  constructor(userId: number) {
    this.userId = userId
  }

  has(notice: PopupNotice): boolean {
    return localStorage.getItem(this.key(notice)) === notice.updated_at
  }

  add(notice: PopupNotice): void {
    localStorage.setItem(this.key(notice), notice.updated_at)
  }

  private key({ id }: PopupNotice): string {
    return `goboard.user.notice.${this.userId}.${id}`
  }
}
