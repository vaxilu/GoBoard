import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { useParams } from "react-router"

import { knowledgeApi, RESTRICTED_MARK } from "../api/knowledge"
import { ArticleView } from "./ArticleView"

export function ArticlePage() {
  const { id = "" } = useParams()
  const query = useQuery(async (signal) => {
    const article = await knowledgeApi.get(id, signal)
    return {
      title: article.title,
      updatedAt: article.updated_at,
      category: article.category,
      body: article.body.replaceAll(
        RESTRICTED_MARK,
        t("此处内容需要有效订阅才能查看")
      ),
      language: article.language,
    }
  }, `${id} ${I18n.language}`)

  return (
    <ArticleView back="/knowledge" backLabel={t("使用文档")} query={query} />
  )
}
