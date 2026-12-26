import { buttonVariants } from "@goboard/shared/components/button"
import {
  DateRanges,
  type DateRange,
} from "@goboard/shared/components/date-range-field"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Card } from "@goboard/shared/components/card"
import { SelectField } from "@goboard/shared/components/fields"
import { DateTime } from "@goboard/shared/lib/date-time"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"
import {
  Activity,
  ArrowDown,
  ArrowUp,
  ChevronRight,
  Coins,
  Percent,
  Server,
  Ticket,
  Users,
  Wallet,
  type LucideIcon,
} from "lucide-react"
import { useId, type ReactNode } from "react"
import { Link } from "react-router"

import {
  Comparisons,
  statsApi,
  type Comparison,
  type Overview,
  type RevenueDay,
} from "../api/stats"
import { useListParams } from "../use-list-params"
import { RevenueReport, revenuePeriods } from "./RevenueReport"
import { TrafficReport } from "./TrafficReport"

export function OverviewPage() {
  const { params, setFilter } = useListParams()
  const overview = useQuery((signal) => statsApi.overview(signal))
  useAutoRefresh(overview, false, 60_000)

  // 两个时间范围记在地址栏，从详情页返回时保留
  const range = (name: string, days: number) => ({
    today: overview.data?.today,
    range: DateRanges.parse(params.get(name), { days }),
    onRange: (range: DateRange) =>
      setFilter(name, DateRanges.format(range), { replace: true }),
  })

  const income = range("revenue", 30)
  const periods = [...revenuePeriods]
  if ("days" in income.range && !periods.includes(income.range.days))
    periods.push(income.range.days)
  const revenue = useQuery(
    (signal) => statsApi.revenue(income.range, signal),
    DateRanges.format(income.range)
  )
  useAutoRefresh(revenue, false, 60_000)

  return (
    <>
      <PageHeader title={t("概览")}>
        <Link to="/system" className={buttonVariants({ variant: "outline" })}>
          <Activity aria-hidden />
          {t("系统状态")}
        </Link>
      </PageHeader>
      <div className="grid grid-cols-1 gap-8">
        <QueryView query={overview}>
          {(data) => (
            <div className="grid grid-cols-1 gap-4 xl:gap-5">
              <Highlights data={data} />
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-[2fr_1fr] xl:gap-5">
                <Card className="px-5">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-lg font-semibold">{t("收入趋势")}</h2>
                    <SelectField
                      label={t("收入趋势")}
                      fieldClassName="w-36 [&>label]:sr-only"
                      className="border-border"
                      value={"days" in income.range ? income.range.days : ""}
                      onChange={(event) =>
                        income.onRange({ days: Number(event.target.value) })
                      }
                    >
                      {!("days" in income.range) && (
                        <option disabled value="">
                          {t("自定义")}
                        </option>
                      )}
                      {periods.map((days) => (
                        <option key={days} value={days}>
                          {t("近 {{count}} 天", { count: days })}
                        </option>
                      ))}
                    </SelectField>
                  </div>
                  <QueryView query={revenue}>
                    {(days) => <RevenueTrend days={days} />}
                  </QueryView>
                </Card>
                <Pending data={data} />
              </div>
              <Summaries data={data} />
            </div>
          )}
        </QueryView>
        <RevenueReport {...income} revenue={revenue} />
        <TrafficReport {...range("traffic", 7)} />
      </div>
    </>
  )
}

function Highlights({ data }: { data: Overview }) {
  const offline = data.server_count - data.online_server_count
  return (
    <ul className="grid grid-cols-2 gap-3 md:gap-4 xl:grid-cols-4 xl:gap-5">
      <Highlight
        icon={Coins}
        label={t("今日收入")}
        value={Money.format(data.today_revenue.current)}
        hint={<Change amount={data.today_revenue} yesterday />}
      />
      <Highlight
        icon={Wallet}
        label={t("本月收入")}
        value={Money.format(data.month_revenue.current)}
        hint={<Change amount={data.month_revenue} />}
      />
      <Highlight
        icon={Users}
        label={t("在线用户")}
        value={I18n.number(data.online_user_count)}
        hint={t("在线设备 {{number}}", {
          number: I18n.number(data.online_device_count),
        })}
      />
      <Highlight
        icon={Server}
        label={t("在线节点")}
        value={
          I18n.number(data.online_server_count) +
          " / " +
          I18n.number(data.server_count)
        }
        hint={
          offline > 0 && (
            <span className="flex items-center gap-2 text-amber-800 dark:text-amber-300">
              <span className="size-2 rounded-full bg-amber-500" />
              {t("离线")} {I18n.number(offline)}
            </span>
          )
        }
      />
    </ul>
  )
}

function Highlight({
  icon: Icon,
  label,
  value,
  hint,
}: {
  icon: LucideIcon
  label: string
  value: string
  hint: ReactNode
}) {
  return (
    <li className="min-w-0">
      <Card className="h-full flex-row gap-3 px-4 xl:py-5">
        <Icon
          aria-hidden
          className="size-10 shrink-0 rounded-xl bg-primary/10 p-2 text-primary max-sm:hidden"
        />
        <div className="@container grid min-w-0 flex-1 grid-cols-1 content-start gap-1.5 wrap-anywhere tabular-nums">
          <span>{label}</span>
          <strong className="text-[clamp(0.875rem,14cqi,1.875rem)] leading-tight tracking-tight">
            {value}
          </strong>
          <div className="text-sm text-muted-foreground">{hint}</div>
        </div>
      </Card>
    </li>
  )
}

function Change({
  amount,
  yesterday = false,
}: {
  amount: Comparison
  yesterday?: boolean
}) {
  if (amount.previous === 0) {
    const value = Money.format(0)
    return yesterday
      ? t("昨日同一时间为 {{value}}", { value })
      : t("上月同期为 {{value}}", { value })
  }
  const change = Comparisons.change(amount)
  const description = yesterday
    ? t("较昨日同一时间 {{change}}", { change })
    : t("较上月同期 {{change}}", { change })
  const up = amount.current > amount.previous
  const Arrow = up ? ArrowUp : ArrowDown
  return (
    <>
      <span className="sr-only">{description}</span>
      <span aria-hidden title={description} className="text-muted-foreground">
        {amount.current !== amount.previous && (
          <Arrow className="inline size-4 align-text-bottom" />
        )}
        {change}
      </span>
    </>
  )
}

function Pending({ data }: { data: Overview }) {
  const rows = [
    [
      Ticket,
      t("待处理工单"),
      data.waiting_tickets,
      "/tickets?reply_status=waiting",
    ],
    [Coins, t("待审核提现"), data.pending_withdrawals, "/withdrawals"],
    [
      Percent,
      t("待处理佣金"),
      data.pending_commissions,
      "/orders?status=completed,surplused&has_commission=true&commission_status=pending",
    ],
  ] as const
  return (
    <Card className="gap-1 px-5">
      <h2 className="py-1 text-lg font-semibold">{t("待办事项")}</h2>
      <ul className="grid grow grid-cols-1 divide-y">
        {rows.map(([Icon, label, count, to]) => (
          <li key={to}>
            <Link
              to={to}
              className="flex h-full items-center gap-3 py-3 hover:text-primary"
            >
              <Icon
                aria-hidden
                className="size-10 shrink-0 rounded-xl bg-primary/10 p-2.5 text-primary"
              />
              <span className="grow wrap-anywhere">{label}</span>
              <b className="text-xl wrap-anywhere tabular-nums">
                {I18n.number(count)}
              </b>
              <ChevronRight
                aria-hidden
                className="size-4 shrink-0 text-muted-foreground rtl:-scale-x-100"
              />
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  )
}

function Summaries({ data }: { data: Overview }) {
  const users = data.new_users
  const traffic = data.traffic_daily
  const peak = Math.max(...traffic, 1)
  return (
    <>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2 xl:gap-5">
        <Card className="px-5">
          <h2 className="text-lg font-semibold">{t("用户统计")}</h2>
          <ul className="grid grid-cols-2 gap-4">
            <Metric
              label={t("用户总数")}
              value={I18n.number(data.user_count)}
              hint={t("有效用户 {{number}}", {
                number: I18n.number(data.active_user_count),
              })}
            />
            <Metric
              label={t("本月新增用户")}
              value={I18n.number(users.current)}
              hint={
                users.previous === 0
                  ? t("上月同期为 {{value}}", { value: I18n.number(0) })
                  : t("较上月同期 {{change}}", {
                      change: Comparisons.change(users),
                    })
              }
            />
          </ul>
          <div
            className="relative mt-auto h-20 opacity-75"
            title={t("近 30 天每日新增用户")}
            role="img"
            aria-label={t("近 30 天每日新增用户")}
          >
            <Area values={data.new_users_daily} />
          </div>
        </Card>
        <Card className="px-5">
          <h2 className="text-lg font-semibold">{t("流量统计")}</h2>
          <ul className="grid grid-cols-2 gap-4">
            <Metric
              label={t("本月上传")}
              value={Traffic.format(data.month_traffic.upload)}
              hint={t("今日 {{value}}", {
                value: Traffic.format(data.today_traffic.upload),
              })}
            />
            <Metric
              label={t("本月下载")}
              value={Traffic.format(data.month_traffic.download)}
              hint={t("今日 {{value}}", {
                value: Traffic.format(data.today_traffic.download),
              })}
            />
          </ul>
          <div
            role="img"
            title={t("近 {{count}} 天流量", { count: 30 })}
            aria-label={t("近 {{count}} 天流量", { count: 30 })}
            className="mt-auto flex h-20 items-end gap-1.5"
            dir="ltr"
          >
            {traffic.map((value, index) => (
              <span
                key={index}
                className="flex-1 rounded-t-xs bg-primary/60"
                style={{ height: `${(value / peak) * 100}%` }}
              />
            ))}
          </div>
        </Card>
      </div>
      <ul className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:gap-5">
        <li>
          <Card className="h-full px-5">
            <div>
              {t("本月发放佣金")}{" "}
              <strong>{Money.format(data.month_commission.current)}</strong>{" "}
              <Change amount={data.month_commission} />
            </div>
          </Card>
        </li>
        <li>
          <Card className="h-full px-5">
            <div>
              {t("累计总流量")}{" "}
              <strong>
                {Traffic.format(
                  data.total_traffic.upload + data.total_traffic.download
                )}
              </strong>{" "}
              <span className="text-muted-foreground">
                {t("上传 {{upload}}，下载 {{download}}", {
                  upload: Traffic.format(data.total_traffic.upload),
                  download: Traffic.format(data.total_traffic.download),
                })}
              </span>
            </div>
          </Card>
        </li>
      </ul>
    </>
  )
}

function Metric({
  label,
  value,
  hint,
}: {
  label: string
  value: string
  hint: string
}) {
  return (
    <li className="grid content-start gap-1 wrap-anywhere text-muted-foreground tabular-nums">
      {label}
      <strong className="text-xl text-foreground sm:text-2xl">{value}</strong>
      <span className="text-xs">{hint}</span>
    </li>
  )
}

function RevenueTrend({ days }: { days: RevenueDay[] }) {
  const values = days.map((day) => day.revenue)
  const ticks = Money.axis(Math.max(...values))
  const peak = ticks.at(-1)!
  if (!peak)
    return (
      <p className="py-16 text-center text-muted-foreground">{t("暂无收入")}</p>
    )
  const last = days.length - 1
  const marks = Math.min(last, 6)
  return (
    <div
      className="@container grid grid-cols-[auto_minmax(0,1fr)] gap-3 pt-3 text-xs text-muted-foreground tabular-nums"
      dir="ltr"
    >
      <div className="flex flex-col-reverse justify-between text-end -my-2">
        {ticks.map((tick) => (
          <span key={tick}>{Money.format(tick)}</span>
        ))}
      </div>
      <div className="relative me-4 h-44 sm:h-52">
        {ticks.map((tick) => (
          <span
            key={tick}
            className="absolute inset-x-0 border-t border-dashed"
            style={{ bottom: `${(tick / peak) * 100}%` }}
          />
        ))}
        <Area values={values} peak={peak} />
        {days.map((day, i) =>
          last <= 30 || i === last ? (
            <span
              key={day.date}
              title={
                DateTime.formatDay(day.date) + " " + Money.format(day.revenue)
              }
              className="absolute size-2 -translate-x-1/2 translate-y-1/2 rounded-full border-2 border-primary bg-card"
              style={{
                left: last ? `${(i / last) * 100}%` : "50%",
                bottom: `${(day.revenue / peak) * 100}%`,
              }}
            />
          ) : null
        )}
      </div>
      <div className="col-start-2 me-4 flex justify-between">
        {Array.from({ length: marks + 1 }, (_, i) => {
          const date = days[Math.round((i * last) / (marks || 1))]!.date
          return (
            <span
              key={date}
              className={i % 2 && i !== marks ? "@max-md:hidden" : ""}
            >
              {DateTime.formatMonthDay(date)}
            </span>
          )
        })}
      </div>
    </div>
  )
}

function Area({
  values,
  peak = Math.max(...values, 1),
}: {
  values: number[]
  peak?: number
}) {
  const id = useId()
  if (values.length < 2) return null
  const points = values
    .map(
      (value, index) =>
        `${(index / (values.length - 1)) * 100},${100 - (value / peak) * 100}`
    )
    .join(" ")
  return (
    <svg
      aria-hidden
      viewBox="0 0 100 100"
      preserveAspectRatio="none"
      className="absolute inset-0 size-full overflow-visible text-primary"
    >
      <defs>
        <linearGradient id={id} x1="0" x2="0" y1="0" y2="1">
          <stop stopColor="currentColor" stopOpacity=".24" />
          <stop offset="1" stopColor="currentColor" stopOpacity=".02" />
        </linearGradient>
      </defs>
      <polygon points={`0,100 ${points} 100,100`} fill={`url(#${id})`} />
      <polyline
        points={points}
        stroke="currentColor"
        strokeWidth="2.5"
        strokeLinejoin="round"
        fill="none"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
