import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Link } from "react-router"

import {
  subscribeTemplateLabels,
  subscribeTemplatesApi,
} from "../api/subscribe-templates"

export function SubscribeTemplatesPage() {
  const templates = useQuery((signal) => subscribeTemplatesApi.list(signal))

  return (
    <>
      <PageHeader title={t("订阅模板")} />
      <QueryView query={templates}>
        {(items) => (
          <DataList
            label={t("订阅模板")}
            rows={items.map((item, id) => ({ ...item, id }))}
            rowKey={({ id }) => id}
            empty={t("暂无订阅模板")}
            columns={[
              {
                header: t("客户端"),
                cell: ({ name }) => subscribeTemplateLabels[name],
              },
              {
                header: t("内容"),
                cell: ({ customized }) => (
                  <Badge tone={customized ? "good" : "neutral"}>
                    {customized ? t("已自定义") : t("默认")}
                  </Badge>
                ),
              },
              {
                header: t("修改时间"),
                cell: ({ updated_at }) =>
                  updated_at === null ? "—" : <DateTimeText iso={updated_at} />,
              },
            ]}
            actions={({ name }) => (
              <Button
                nativeButton={false}
                role={undefined}
                render={<Link to={`/subscribe-templates/${name}`} />}
                size="sm"
                variant="outline"
                aria-label={t("编辑 {{name}}", {
                  name: subscribeTemplateLabels[name],
                })}
              >
                {t("编辑")}
              </Button>
            )}
          />
        )}
      </QueryView>
    </>
  )
}
