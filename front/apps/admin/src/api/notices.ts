import { ContentResource } from "./content"

export interface NoticeInput {
  title: string
  content: string
  image_url: string
  tags: string[]
  popup: boolean
  visible: boolean
}

export interface Notice extends Omit<NoticeInput, "content" | "image_url"> {
  id: number
  created_at: string
  updated_at: string
}

export type NoticeDetail = Notice & NoticeInput

export const noticesApi = new ContentResource<
  Notice,
  NoticeInput,
  NoticeDetail
>("/notices")
