import { Button } from "@goboard/shared/components/button"
import { DateField, SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { I18n, t } from "@goboard/shared/lib/i18n"

import {
  resetSourceLabels,
  trafficResetsApi,
  type ResetSource,
} from "../api/traffic-resets"
import { useListParams } from "../use-list-params"
import { ResetLogs } from "./ResetLogs"

const STATS_DAYS = 30

export function TrafficResetsPage() {
  const { params, setFilter } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    source: params.get("source") ?? "",
    from: params.get("from") ?? "",
    to: params.get("to") ?? "",
  }
  const stats = useQuery((signal) => trafficResetsApi.stats(STATS_DAYS, signal))
  const { pending, run } = useAction()

  return (
    <>
      <PageHeader title={t("流量重置")}>
        <Button
          variant="outline"
          disabled={pending}
          onClick={() =>
            void run(() =>
              trafficResetsApi
                .export(filter)
                .catch((error: unknown) =>
                  Toast.error(ApiError.messageOf(error))
                )
            )
          }
        >
          {pending ? t("导出中…") : t("导出")}
        </Button>
      </PageHeader>
      <QueryView query={stats}>
        {(counts) => (
          <section className="mb-6">
            <h2 className="mb-3 font-medium">
              {t("近 {{count}} 天重置次数", { count: STATS_DAYS })}
            </h2>
            <ul className="grid grid-cols-2 gap-3 md:grid-cols-5">
              {Object.entries(resetSourceLabels).map(([source, label]) => (
                <StatCard
                  key={source}
                  label={t(label)}
                  value={I18n.number(counts[source as ResetSource])}
                />
              ))}
            </ul>
          </section>
        )}
      </QueryView>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_11rem_11rem_11rem]"
        count={[filter.source, filter.from, filter.to].filter(Boolean).length}
        search={
          <SearchForm
            label={t("邮箱")}
            inputMode="email"
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        <SelectField
          label={t("来源")}
          fieldClassName="max-lg:col-span-2"
          value={filter.source}
          onChange={({ target }) => setFilter("source", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(resetSourceLabels).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <DateField
          label={t("开始日期")}
          max={filter.to || undefined}
          value={filter.from}
          onChange={(from) => setFilter("from", from, { replace: true })}
        />
        <DateField
          label={t("结束日期")}
          min={filter.from || undefined}
          value={filter.to}
          onChange={(to) => setFilter("to", to, { replace: true })}
        />
      </ListFilters>
      <ResetLogs filter={filter} />
    </>
  )
}
