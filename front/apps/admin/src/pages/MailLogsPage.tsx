import { DataList } from "@goboard/shared/components/data-list"
import { SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge } from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { mailApi, mailTemplateLabels } from "../api/mail"
import { useListParams } from "../use-list-params"
import { Broadcasts } from "./Broadcasts"

export function MailLogsPage() {
  const { params, page, setPage, setFilter } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    template: params.get("template") ?? "",
    status: params.get("status") ?? "",
  }
  const logs = useQuery(
    (signal) => mailApi.logs(page, filter, signal),
    JSON.stringify([page, filter])
  )

  return (
    <>
      <PageHeader title={t("发送日志")} />
      <Broadcasts />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_11rem_11rem]"
        count={[filter.template, filter.status].filter(Boolean).length}
        search={
          <SearchForm
            label={t("收件邮箱")}
            inputMode="email"
            value={filter.q}
            onSearch={(text) => setFilter("q", text)}
          />
        }
      >
        <SelectField
          label={t("邮件模板")}
          value={filter.template}
          onChange={({ target }) => setFilter("template", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(mailTemplateLabels).map(([name, label]) => (
            <option key={name} value={name}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("结果")}
          value={filter.status}
          onChange={({ target }) => setFilter("status", target.value)}
        >
          <option value="">{t("全部")}</option>
          <option value="sent">{t("已发送")}</option>
          <option value="failed">{t("失败")}</option>
        </SelectField>
      </ListFilters>
      <QueryView query={logs}>
        {({ items, total }) => (
          <>
            <DataList
              label={t("发送日志")}
              rows={items}
              rowKey={(log) => log.id}
              empty={t("没有符合条件的发送日志")}
              columns={[
                {
                  header: t("收件邮箱"),
                  cell: ({ email }) => <bdi>{email}</bdi>,
                },
                {
                  header: t("邮件模板"),
                  cell: ({ template }) => t(mailTemplateLabels[template]),
                },
                {
                  header: t("主题"),
                  long: true,
                  cell: ({ subject }) => <bdi>{subject}</bdi>,
                },
                {
                  header: t("结果"),
                  cell: ({ error }) => (
                    <Badge tone={error ? "danger" : "good"}>
                      {error ? t("失败") : t("已发送")}
                    </Badge>
                  ),
                },
                {
                  header: t("错误"),
                  long: true,
                  cell: ({ error }) => error || "—",
                },
                {
                  header: t("时间"),
                  cell: ({ created_at }) => <DateTimeText iso={created_at} />,
                },
              ]}
            />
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
