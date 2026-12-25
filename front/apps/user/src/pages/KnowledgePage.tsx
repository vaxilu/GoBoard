import { EmptyState } from "@goboard/shared/components/empty-state"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Link, useSearchParams } from "react-router"

import { knowledgeApi } from "../api/knowledge"

export function KnowledgePage() {
  const [params, setParams] = useSearchParams()
  const q = params.get("q") ?? ""
  const articles = useQuery(
    (signal) => knowledgeApi.list(I18n.language, q, signal),
    `${I18n.language} ${q}`
  )

  return (
    <>
      <PageHeader title={t("使用文档")} />
      <SearchForm
        className="mb-4 max-w-md"
        label={t("搜索标题和内容")}
        value={q}
        maxLength={100}
        onSearch={(next) => setParams(next === "" ? {} : { q: next })}
      />
      <QueryView query={articles}>
        {({ language, categories }) =>
          categories.length === 0 ? (
            <EmptyState>
              {q === "" ? t("暂无文档") : t("没有找到相关文档")}
            </EmptyState>
          ) : (
            <div
              lang={language}
              className="grid items-start gap-4 lg:grid-cols-2"
            >
              {categories.map(({ name, articles }) => (
                <section key={name} aria-label={name} className="min-w-0">
                  <h2 dir="auto" className="mb-2 font-medium wrap-anywhere">
                    {name}
                  </h2>
                  <ul className="divide-y overflow-hidden rounded-xl bg-card text-sm ring-1 ring-foreground/10">
                    {articles.map((article) => (
                      <li key={article.id}>
                        <Link
                          to={`/knowledge/${article.id}`}
                          className="flex min-h-11 items-center justify-between gap-4 px-4 py-2.5 -outline-offset-2 hover:bg-muted/50"
                        >
                          <bdi className="min-w-0 wrap-anywhere">
                            {article.title}
                          </bdi>
                          <time
                            dateTime={article.updated_at}
                            className="shrink-0 text-muted-foreground"
                          >
                            {DateTime.formatDate(article.updated_at)}
                          </time>
                        </Link>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>
          )
        }
      </QueryView>
    </>
  )
}
