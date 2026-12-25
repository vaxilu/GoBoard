import { ApiClient } from "@goboard/shared/lib/api-client"
import type { Language } from "@goboard/shared/lib/i18n"

import { client } from "./client"

export interface ArticleSummary {
  id: number
  title: string
  updated_at: string
}

export interface ArticleList {
  // 没有所请求语言的文章时，返回其他语言
  language: Language
  categories: { name: string; articles: ArticleSummary[] }[]
}

export interface Article extends ArticleSummary {
  language: Language
  category: string
  body: string
}

// 后端在受限内容的位置留下的标记
export const RESTRICTED_MARK = "<!--access denied-->"

export const knowledgeApi = {
  list: (language: Language, q: string, signal: AbortSignal) =>
    client.get<ArticleList>(
      ApiClient.withQuery("/knowledge", { language, q }),
      signal
    ),
  get: (id: string, signal: AbortSignal) =>
    client.get<Article>(`/knowledge/${id}`, signal),
}
