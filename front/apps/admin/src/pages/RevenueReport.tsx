import { Button } from "@goboard/shared/components/button"
import {
  DateRangeField,
  DateRanges,
  type DateRange,
} from "@goboard/shared/components/date-range-field"
import { SelectField } from "@goboard/shared/components/fields"
import { QueryView } from "@goboard/shared/components/query-view"
import { SeriesChart } from "@goboard/shared/components/series-chart"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { statsApi, type RevenueDay } from "../api/stats"
import { useListParams } from "../use-list-params"
import { RankCard } from "./RankCard"

export interface ReportProps {
  range: DateRange
  // 服务器的日期，读取完成前为空
  today: string | undefined
  onRange: (range: DateRange) => void
}

export function RevenueReport({ range, today, onRange }: ReportProps) {
  const key = DateRanges.format(range)
  const revenue = useQuery((signal) => statsApi.revenue(range, signal), key)
  useAutoRefresh(revenue, false, 60_000)
  const { params, setFilter } = useListParams()
  const counting = params.get("metric") === "count"
  const { pending, run } = useAction()

  return (
    <section aria-labelledby="revenue" className="grid grid-cols-1 gap-4">
      <h2 id="revenue" className="text-lg font-semibold">
        {t("收入")}
      </h2>
      <div className="grid gap-3 sm:flex sm:flex-wrap sm:items-start">
        <DateRangeField
          label={t("时间范围")}
          presets={[7, 30, 90, 180, 365]}
          value={range}
          today={today}
          onChange={onRange}
        />
        <SelectField
          label={t("指标")}
          fieldClassName="sm:w-32"
          value={counting ? "count" : ""}
          onChange={({ target }) =>
            setFilter("metric", target.value, { replace: true })
          }
        >
          <option value="">{t("金额")}</option>
          <option value="count">{t("笔数")}</option>
        </SelectField>
        <Button
          variant="outline"
          className="sm:mt-5.5"
          disabled={pending}
          onClick={() =>
            void run(() =>
              statsApi
                .exportRevenue(range)
                .catch((error: unknown) =>
                  Toast.error(ApiError.messageOf(error))
                )
            )
          }
        >
          {pending ? t("导出中…") : t("导出")}
        </Button>
      </div>
      <QueryView query={revenue}>
        {(days) => <Revenue days={days} counting={counting} />}
      </QueryView>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        <RankCard
          title={t("用户消费排行")}
          description={t("按付款金额")}
          empty={t("暂无收入")}
          load={(signal) => statsApi.payers(range, signal)}
          range={key}
          format={Money.format}
          item={({ id, email, amount, count }) => ({
            id,
            name: email,
            value: amount,
            note: t("付款 {{count}} 笔", { count }),
            to: `/users/${id}`,
          })}
        />
        <RankCard
          title={t("邀请排行")}
          description={t("按邀请注册的用户数")}
          empty={t("暂无邀请注册的用户")}
          load={(signal) => statsApi.inviters(range, signal)}
          range={key}
          format={(value) => I18n.number(value)}
          item={({ id, email, invitees, commission }) => ({
            id,
            name: email,
            value: invitees,
            note: t("获得佣金 {{amount}}", {
              amount: Money.format(commission),
            }),
            to: `/users/${id}`,
          })}
        />
      </div>
    </section>
  )
}

function Revenue({
  days,
  counting,
}: {
  days: RevenueDay[]
  counting: boolean
}) {
  const sum = (name: Exclude<keyof RevenueDay, "date">) =>
    days.reduce((total, day) => total + day[name], 0)
  const revenue = sum("revenue")
  const count = sum("revenue_count")
  const commission = sum("commission")
  const commissionCount = sum("commission_count")
  const from = days[0]!.date
  const to = days.at(-1)!.date

  return (
    <div className="grid grid-cols-1 gap-4">
      <ul className="grid grid-cols-2 gap-3 md:gap-4 xl:grid-cols-4">
        <StatCard
          label={t("总收入")}
          value={Money.format(revenue)}
          hint={t("{{count}} 笔", { count })}
        />
        <StatCard
          label={t("平均每笔收款")}
          value={count === 0 ? "—" : Money.format(Math.round(revenue / count))}
        />
        <StatCard
          label={t("发放佣金")}
          value={Money.format(commission)}
          hint={
            commissionCount === 0
              ? t("{{count}} 笔", { count: 0 })
              : t("{{count}} 笔，平均 {{amount}}", {
                  count: commissionCount,
                  amount: Money.format(
                    Math.round(commission / commissionCount)
                  ),
                })
          }
        />
        <StatCard
          label={t("佣金占收入")}
          value={revenue === 0 ? "—" : I18n.percent(commission / revenue, 2)}
        />
      </ul>
      <SeriesChart
        // 范围变化后默认选中最后一天
        key={`${from}_${to}`}
        kind="line"
        title={counting ? t("收款与佣金笔数") : t("收入与佣金")}
        summary={t("{{from}} 至 {{to}}", {
          from: DateTime.formatDay(from),
          to: DateTime.formatDay(to),
        })}
        label={t("按日期查看收入与佣金")}
        empty={t("暂无收入")}
        format={counting ? undefined : Money.format}
        axis={counting ? undefined : Money.axis}
        points={days.map(({ date }) => ({
          label: DateTime.formatDay(date),
          tick: DateTime.formatMonthDay(date),
        }))}
        series={[
          {
            name: counting ? t("收款") : t("收入"),
            values: days.map((day) =>
              counting ? day.revenue_count : day.revenue
            ),
          },
          {
            name: t("佣金"),
            values: days.map((day) =>
              counting ? day.commission_count : day.commission
            ),
          },
        ]}
      />
    </div>
  )
}
