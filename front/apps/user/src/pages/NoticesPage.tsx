import { EmptyState } from "@goboard/shared/components/empty-state"
import { PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { useListParams } from "@goboard/shared/hooks/use-list-params"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { noticesApi } from "../api/notices"
import { NoticeCard } from "./NoticeCard"

export function NoticesPage() {
  const { page, setPage } = useListParams()
  const notices = useQuery(
    (signal) => noticesApi.list(page, signal),
    String(page)
  )

  return (
    <>
      <PageHeader title={t("公告")} />
      <QueryView query={notices}>
        {({ items, total }) => (
          <>
            {items.length === 0 ? (
              <EmptyState>{t("暂无公告")}</EmptyState>
            ) : (
              <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {items.map((notice) => (
                  <li key={notice.id} className="min-w-0">
                    <NoticeCard notice={notice} />
                  </li>
                ))}
              </ul>
            )}
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
    </>
  )
}
