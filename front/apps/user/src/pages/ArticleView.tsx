import { buttonVariants } from "@goboard/shared/components/button"
import { Markdown } from "@goboard/shared/components/markdown"
import { DateTimeText } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import type { Query } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { ArrowLeft } from "lucide-react"
import { Link } from "react-router"

export interface ArticleContent {
  title: string
  updatedAt: string
  body: string
  category?: string
  tags?: string[]
  imageUrl?: string
  language?: string
}

// 公告与知识库文章的详情
export function ArticleView({
  back,
  backLabel,
  query,
}: {
  back: string
  backLabel: string
  query: Query<ArticleContent>
}) {
  return (
    <div className="mx-auto max-w-3xl">
      <Link
        to={back}
        className={buttonVariants({
          variant: "ghost",
          className: "-ms-3 mb-2",
        })}
      >
        <ArrowLeft className="rtl:-scale-x-100" />
        {backLabel}
      </Link>
      {!query.data && <h1 className="sr-only">{backLabel}</h1>}
      <QueryView query={query}>
        {({ title, updatedAt, body, category, tags, imageUrl, language }) => (
          <article
            lang={language}
            className="rounded-xl bg-card p-4 ring-1 ring-foreground/10 sm:p-6"
          >
            <h1 dir="auto" className="text-xl font-semibold wrap-anywhere">
              {title}
            </h1>
            <p className="mt-2 mb-5 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
              <span>
                {t("最后更新")} <DateTimeText iso={updatedAt} />
              </span>
              {category && (
                <bdi className="min-w-0 wrap-anywhere">{category}</bdi>
              )}
              {tags?.map((tag) => (
                <Badge key={tag} tone="neutral">
                  {tag}
                </Badge>
              ))}
            </p>
            {imageUrl && (
              <img
                src={imageUrl}
                alt=""
                referrerPolicy="no-referrer"
                className="mb-5 max-h-80 w-full rounded-lg object-cover"
              />
            )}
            <Markdown>{body}</Markdown>
          </article>
        )}
      </QueryView>
    </div>
  )
}
