import type { Language } from "@goboard/shared/lib/i18n"

import { ContentResource } from "./content"

export interface ArticleInput {
  language: Language
  category: string
  title: string
  body: string
  visible: boolean
}

export interface Article extends Omit<ArticleInput, "body"> {
  id: number
  updated_at: string
}

export type ArticleDetail = Article & ArticleInput

export const knowledgeApi = new ContentResource<
  Article,
  ArticleInput,
  ArticleDetail
>("/knowledge")

// 正文中的受限标记，写法与后端一致：只接受 ASCII 空白，写错的标记不生效
export class AccessMarks {
  private static readonly pattern =
    /<!--[\t\n\f\r ]*access[\t\n\f\r ]+start[\t\n\f\r ]*-->([\s\S]*?)(?:<!--[\t\n\f\r ]*access[\t\n\f\r ]+end[\t\n\f\r ]*-->|$)/i

  // 奇数下标为受限段落，其余为公开内容
  static split(body: string): string[] {
    return body.split(AccessMarks.pattern)
  }
}
