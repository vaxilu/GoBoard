import { buttonVariants } from "@goboard/shared/components/button"
import {
  DateRanges,
  type DateRange,
} from "@goboard/shared/components/date-range-field"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatCard } from "@goboard/shared/components/stat-card"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"
import { Link } from "react-router"

import {
  Comparisons,
  statsApi,
  type Comparison,
  type Overview,
} from "../api/stats"
import { useListParams } from "../use-list-params"
import { RevenueReport } from "./RevenueReport"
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

  return (
    <>
      <PageHeader title={t("概览")}>
        <Link to="/system" className={buttonVariants({ variant: "outline" })}>
          {t("系统状态")}
        </Link>
      </PageHeader>
      <div className="grid grid-cols-1 gap-8">
        <QueryView query={overview}>
          {(data) => <OverviewCards data={data} />}
        </QueryView>
        <RevenueReport {...range("revenue", 30)} />
        <TrafficReport {...range("traffic", 7)} />
      </div>
    </>
  )
}

function OverviewCards({ data }: { data: Overview }) {
  const yesterday = (value: Comparison) =>
    value.previous === 0
      ? t("昨日同一时间为 {{value}}", { value: Money.format(0) })
      : t("较昨日同一时间 {{change}}", { change: Comparisons.change(value) })
  const lastMonth = (value: Comparison, format: (value: number) => string) =>
    value.previous === 0
      ? t("上月同期为 {{value}}", { value: format(0) })
      : t("较上月同期 {{change}}", { change: Comparisons.change(value) })
  const traffic = (name: "upload" | "download") => ({
    value: Traffic.format(data.month_traffic[name]),
    hint: t("今日 {{value}}", {
      value: Traffic.format(data.today_traffic[name]),
    }),
  })

  return (
    <ul className="grid grid-cols-2 gap-3 md:gap-4 xl:grid-cols-4">
      <StatCard
        label={t("今日收入")}
        value={Money.format(data.today_revenue.current)}
        hint={yesterday(data.today_revenue)}
      />
      <StatCard
        label={t("本月收入")}
        value={Money.format(data.month_revenue.current)}
        hint={lastMonth(data.month_revenue, Money.format)}
      />
      <StatCard
        label={t("本月发放佣金")}
        value={Money.format(data.month_commission.current)}
        hint={lastMonth(data.month_commission, Money.format)}
      />
      <StatCard
        label={t("待处理佣金")}
        value={I18n.number(data.pending_commissions)}
        attention={data.pending_commissions > 0}
        to="/orders?status=completed,surplused&has_commission=true&commission_status=pending"
      />
      <StatCard
        label={t("待处理工单")}
        value={I18n.number(data.waiting_tickets)}
        attention={data.waiting_tickets > 0}
        to="/tickets?reply_status=waiting"
      />
      <StatCard
        label={t("待审核提现")}
        value={I18n.number(data.pending_withdrawals)}
        attention={data.pending_withdrawals > 0}
        to="/withdrawals"
      />
      <StatCard
        label={t("本月新增用户")}
        value={I18n.number(data.new_users.current)}
        hint={lastMonth(data.new_users, I18n.number)}
      />
      <StatCard
        label={t("用户总数")}
        value={I18n.number(data.user_count)}
        hint={t("有效用户 {{number}}", {
          number: I18n.number(data.active_user_count),
        })}
      />
      <StatCard
        label={t("在线用户")}
        value={I18n.number(data.online_user_count)}
        hint={t("在线设备 {{number}}", {
          number: I18n.number(data.online_device_count),
        })}
      />
      <StatCard
        label={t("在线节点")}
        value={I18n.number(data.online_server_count)}
        total={I18n.number(data.server_count)}
      />
      <StatCard label={t("本月上传")} {...traffic("upload")} />
      <StatCard label={t("本月下载")} {...traffic("download")} />
      <StatCard
        label={t("累计总流量")}
        value={Traffic.format(
          data.total_traffic.upload + data.total_traffic.download
        )}
        hint={t("上传 {{upload}}，下载 {{download}}", {
          upload: Traffic.format(data.total_traffic.upload),
          download: Traffic.format(data.total_traffic.download),
        })}
      />
    </ul>
  )
}
