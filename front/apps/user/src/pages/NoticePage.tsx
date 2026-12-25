import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useParams } from "react-router"

import { noticesApi } from "../api/notices"
import { ArticleView } from "./ArticleView"

export function NoticePage() {
  const { id = "" } = useParams()
  const query = useQuery(async (signal) => {
    const notice = await noticesApi.get(id, signal)
    return {
      title: notice.title,
      updatedAt: notice.updated_at,
      tags: notice.tags,
      body: notice.content,
      imageUrl: notice.image_url,
    }
  }, id)

  return <ArticleView back="/notices" backLabel={t("公告")} query={query} />
}
