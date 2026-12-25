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
import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { page } from "@goboard/shared/lib/page"
import { Limit, Rate, Traffic } from "@goboard/shared/lib/units"
import { Download, QrCode } from "lucide-react"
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
        <HomeNotices />
        <QueryView query={subscription}>
          {(data) => (
            <div className="grid gap-4 md:grid-cols-2">
              <SubscribeCard
                address={data.subscribe_url}
                onReset={subscription.reload}
              />
              <StatusCard subscription={data} />
            </div>
          )}
        </QueryView>
        <QueryView query={traffic}>
          {(items) => (
            <div className="grid gap-4">
              <TrafficChart items={items} />
              <RateCard days={items} />
            </div>
          )}
        </QueryView>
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
  const hasPlan = subscription.status !== "none"

  return (
    <Card>
      <CardHeader className="grid-cols-[1fr_auto]">
        <CardTitle className="min-w-0 wrap-anywhere">
          <h2>
            <bdi>{subscription.plan_name ?? t("我的套餐")}</bdi>
          </h2>
        </CardTitle>
        <StatusBadge status={subscription.status} />
      </CardHeader>
      <CardContent className="grid gap-5">
        {hasPlan && (
          <>
            <TrafficMeter
              className="text-base font-medium"
              used={subscription.upload + subscription.download}
              limit={subscription.traffic_limit}
            />
            <Details
              items={[
                [
                  t("到期时间"),
                  subscription.expired_at === null ? (
                    t("长期有效")
                  ) : (
                    <DateTimeText iso={subscription.expired_at} />
                  ),
                ],
                [
                  t("下次重置流量"),
                  subscription.next_reset_at === null ? (
                    t("不重置")
                  ) : (
                    <DateTimeText iso={subscription.next_reset_at} />
                  ),
                ],
                [t("限速"), Limit.speed(subscription.speed_limit)],
                [
                  t("在线设备"),
                  `${I18n.number(subscription.online_devices)} / ${Limit.devices(subscription.device_limit)}`,
                ],
              ]}
            />
          </>
        )}
        <Details items={[[t("余额"), Money.format(subscription.balance)]]} />
        <PlanActions subscription={subscription} />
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
    <div className="flex flex-wrap gap-2 empty:hidden">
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
            variant: expiring ? "default" : "outline",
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
  address,
  onReset,
}: {
  address: string
  onReset: () => void
}) {
  const [dialog, setDialog] = useState<"import" | "qrcode">()
  const close = () => setDialog(undefined)
  const target = new URL(address, window.location.origin)
  if (usePrivateConfig()?.force_https) target.protocol = "https:"
  const url = target.href

  return (
    // 手机上排在套餐前面，宽屏在右侧
    <Card className="md:order-last">
      <CardHeader>
        <CardTitle>
          <h2>{t("订阅地址")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">
        <p
          dir="ltr"
          className="rounded-lg bg-muted p-3 font-mono text-sm break-all select-all"
        >
          {url}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button onClick={() => setDialog("import")}>
            <Download />
            {t("一键导入")}
          </Button>
          <CopyButton text={url} label={t("复制")} />
          <Button variant="outline" onClick={() => setDialog("qrcode")}>
            <QrCode />
            {t("二维码")}
          </Button>
          <ResetSubscriptionButton onReset={onReset} />
        </div>
      </CardContent>
      <Suspense>
        {dialog === "import" && <ImportModal url={url} onClose={close} />}
        {dialog === "qrcode" && <QrCodeModal url={url} onClose={close} />}
      </Suspense>
    </Card>
  )
}
