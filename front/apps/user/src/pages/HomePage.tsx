import { Button, buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatusBadge } from "@goboard/shared/components/status-badge"
import { TrafficChart } from "@goboard/shared/components/traffic-chart"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { page } from "@goboard/shared/lib/page"
import { Limit, Rate, Traffic } from "@goboard/shared/lib/units"
import { Download, Link2, Package, QrCode } from "lucide-react"
import { Suspense, useState } from "react"
import { Link } from "react-router"

import { plansApi } from "../api/plans"
import { subscriptionApi, type Subscription } from "../api/subscription"
import { RateUsages, trafficApi, type UserTrafficDay } from "../api/traffic"
import { ResetSubscriptionButton } from "../components/reset-subscription"
import { PlanPeriods } from "../plan-periods"
import { usePrivateConfig } from "../site-config"
import { UnfinishedOrderNotice, useUnfinishedOrder } from "../UnfinishedOrder"
import { HomeNotices } from "./HomeNotices"
import { OpenTicketNotice } from "./OpenTicketNotice"

const ImportModal = page(() => import("./ImportModal"), "ImportModal")
const QrCodeModal = page(() => import("./QrCodeModal"), "QrCodeModal")

export function HomePage() {
  const subscription = useQuery((signal) => subscriptionApi.get(signal))
  const traffic = useQuery((signal) => trafficApi.recent(signal))
  const unfinished = useUnfinishedOrder()

  return (
    <>
      <PageHeader title={t("首页")} />
      <div className="grid gap-4">
        {unfinished && <UnfinishedOrderNotice order={unfinished} />}
        <OpenTicketNotice />
        <QueryView query={subscription}>
          {(data) => (
            <div className="grid gap-4 md:grid-cols-[minmax(0,3fr)_minmax(20rem,2fr)]">
              <StatusCard subscription={data} />
              <SubscribeCard
                subscription={data}
                onReset={subscription.reload}
              />
            </div>
          )}
        </QueryView>
        <QueryView query={traffic}>
          {(items) => (
            <div className="grid gap-4 [--chart-2:color-mix(in_oklab,var(--primary)_46%,var(--card))]">
              <TrafficChart items={items} />
              <RateCard days={items} />
            </div>
          )}
        </QueryView>
        <HomeNotices />
      </div>
    </>
  )
}

function RateCard({ days }: { days: UserTrafficDay[] }) {
  const usages = RateUsages.total(days)
  if (usages.length === 0) return null
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t("各倍率用量")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <Details
          items={usages.map(({ rate_percent, upload, download, charged }) => [
            Rate.format(rate_percent),
            t("实际 {{used}}，计入额度 {{charged}}", {
              used: Traffic.format(upload + download),
              charged: Traffic.format(charged),
            }),
          ])}
        />
        <Link
          to="/traffic"
          className={buttonVariants({ variant: "outline", className: "mt-4" })}
        >
          {t("流量明细")}
        </Link>
      </CardContent>
    </Card>
  )
}

function StatusCard({ subscription }: { subscription: Subscription }) {
  const { upload, download, traffic_limit, expired_at, next_reset_at } =
    subscription
  const used = upload + download
  const ratio = traffic_limit > 0 ? Math.min(1, used / traffic_limit) : 0

  return (
    <Card className="justify-center">
      <CardHeader className="flex items-start gap-3">
        <Package
          aria-hidden
          className="size-10 shrink-0 rounded-xl bg-primary/10 p-2 text-primary"
        />
        <div className="flex min-h-10 min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
          <CardTitle className="min-w-0 text-lg font-semibold wrap-anywhere">
            <h2>
              <bdi>{subscription.plan_name ?? t("我的套餐")}</bdi>
            </h2>
          </CardTitle>
          <StatusBadge status={subscription.status} activeTone="primary" />
        </div>
      </CardHeader>
      <CardContent className="grid gap-4 wrap-anywhere tabular-nums">
        {subscription.status !== "none" && (
          <>
            <div className="grid gap-1">
              <div className="text-muted-foreground">{t("已用流量")}</div>
              <div className="text-base text-muted-foreground">
                <strong className="text-3xl text-foreground lg:text-4xl">
                  {Traffic.format(used)}
                </strong>{" "}
                / {Traffic.format(traffic_limit)}
              </div>
              <div
                role="meter"
                aria-label={t("已用流量")}
                aria-valuenow={Math.round(ratio * 100)}
                aria-valuemin={0}
                aria-valuemax={100}
                className="flex items-center gap-3"
              >
                <div className="h-2 flex-1 overflow-hidden rounded-full bg-primary/10">
                  <div
                    className="h-full rounded-full bg-primary"
                    style={{ width: `${ratio * 100}%` }}
                  />
                </div>
                {I18n.percent(ratio)}
              </div>
            </div>
            <dl className="grid grid-cols-2 gap-3 border-t pt-3">
              <div>
                <dt className="text-muted-foreground">{t("到期时间")}</dt>
                <dd className="font-semibold">
                  {expired_at ? (
                    <DateTimeText iso={expired_at} />
                  ) : (
                    t("长期有效")
                  )}
                </dd>
              </div>
              <div>
                <dt className="text-muted-foreground">{t("下次重置流量")}</dt>
                <dd className="font-semibold">
                  {next_reset_at ? (
                    <DateTimeText iso={next_reset_at} />
                  ) : (
                    t("不重置")
                  )}
                </dd>
              </div>
            </dl>
          </>
        )}
        <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
          {subscription.status !== "none" && (
            <>
              <span>
                {t("限速")} {Limit.speed(subscription.speed_limit)}
              </span>
              <span>
                {t("在线设备")} {I18n.number(subscription.online_devices)} /{" "}
                {Limit.devices(subscription.device_limit)}
              </span>
            </>
          )}
          <span>
            {t("余额")} {Money.format(subscription.balance)}
          </span>
        </div>
      </CardContent>
    </Card>
  )
}

const DAY = 86_400_000

// 按订阅状态引导购买、续费或重置流量
function PlanActions({ subscription }: { subscription: Subscription }) {
  const { plan_id, status, expired_at, traffic_limit } = subscription
  const { data: plan } = useQuery(
    async (signal) =>
      plan_id === null ? undefined : plansApi.get(plan_id, signal),
    String(plan_id)
  )
  if (plan_id === null) {
    return (
      <Link to="/plans" className={buttonVariants()}>
        {t("选购套餐")}
      </Link>
    )
  }
  if (!plan) return null

  const used = subscription.upload + subscription.download
  const renewal =
    expired_at !== null && plan.availability === "available"
      ? PlanPeriods.recurring(plan)[0]
      : undefined
  const expiring =
    expired_at !== null && Date.parse(expired_at) - Date.now() < 7 * DAY
  const resettable = plan.resettable && used >= traffic_limit * 0.8
  // 套餐已不能继续使用，又无法续费或重置时，引导更换
  const stuck =
    (status === "expired" && !renewal) ||
    (status === "exhausted" && !resettable)

  return (
    <div className="flex flex-wrap gap-2 empty:hidden *:grow">
      {resettable && (
        <Link
          to={`/plans/${plan_id}?period=reset_traffic`}
          className={buttonVariants()}
        >
          {t("重置流量")}
        </Link>
      )}
      {renewal && (
        <Link
          to={`/plans/${plan_id}?period=${renewal}`}
          className={buttonVariants({
            variant: expiring || !resettable ? "default" : "outline",
          })}
        >
          {t("续费")}
        </Link>
      )}
      {stuck && (
        <Link to="/plans" className={buttonVariants({ variant: "outline" })}>
          {t("选购套餐")}
        </Link>
      )}
    </div>
  )
}

function SubscribeCard({
  subscription,
  onReset,
}: {
  subscription: Subscription
  onReset: () => void
}) {
  const [dialog, setDialog] = useState<"import" | "qrcode">()
  const close = () => setDialog(undefined)
  const target = new URL(subscription.subscribe_url, window.location.origin)
  if (usePrivateConfig()?.force_https) target.protocol = "https:"
  const url = target.href

  return (
    <Card>
      <CardHeader className="flex flex-wrap items-center justify-between gap-1 [&>button]:bg-transparent [&>button]:px-1 [&>button:hover]:bg-destructive/10">
        <CardTitle>
          <h2 className="flex items-center gap-3 text-lg font-semibold">
            <Link2
              aria-hidden
              className="size-10 shrink-0 rounded-xl bg-primary/10 p-2 text-primary"
            />
            {t("订阅地址")}
          </h2>
        </CardTitle>
        <ResetSubscriptionButton onReset={onReset} />
      </CardHeader>
      <CardContent className="flex grow flex-col justify-between gap-4">
        <div className="grid grid-cols-3 gap-2 [&>button]:h-auto [&>button]:flex-col [&>button]:border-transparent [&>button]:bg-primary/8 [&>button]:px-1 [&>button]:py-3 [&>button]:wrap-anywhere [&>button]:whitespace-normal [&>button:hover]:bg-primary/15 [&_button_svg]:size-6 [&_button_svg]:text-primary">
          <Button variant="outline" onClick={() => setDialog("import")}>
            <Download />
            {t("一键导入")}
          </Button>
          <CopyButton text={url} label={t("复制")} />
          <Button variant="outline" onClick={() => setDialog("qrcode")}>
            <QrCode />
            {t("二维码")}
          </Button>
        </div>
        <p
          dir="ltr"
          className="rounded-lg bg-muted p-2 font-mono text-xs break-all select-all"
        >
          {url}
        </p>
        <PlanActions subscription={subscription} />
      </CardContent>
      <Suspense>
        {dialog === "import" && <ImportModal url={url} onClose={close} />}
        {dialog === "qrcode" && <QrCodeModal url={url} onClose={close} />}
      </Suspense>
    </Card>
  )
}
