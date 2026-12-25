import { Button } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { FormError, InputField } from "@goboard/shared/components/fields"
import { GiftRewardList } from "@goboard/shared/components/gift-reward"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge } from "@goboard/shared/components/status-badge"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useListParams } from "@goboard/shared/hooks/use-list-params"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Limit, Rate, Traffic } from "@goboard/shared/lib/units"
import { useState, type ReactNode } from "react"

import {
  giftCardsApi,
  type GiftLook,
  type GiftOffer,
  type GiftRecord,
  type GiftResult,
} from "../api/gift-cards"

export function GiftCardsPage() {
  const { page, setPage, setFilters } = useListParams()
  const history = useQuery(
    (signal) => giftCardsApi.history(page, signal),
    String(page)
  )

  return (
    <>
      <PageHeader title={t("礼品卡")} />
      <div className="grid items-start gap-4 lg:grid-cols-2">
        <Redeem
          onRedeemed={() => {
            setFilters({})
            history.reload()
          }}
        />
        <Card>
          <CardHeader>
            <CardTitle>
              <h2>{t("兑换记录")}</h2>
            </CardTitle>
          </CardHeader>
          <CardContent>
            <QueryView query={history}>
              {({ items, total }) => (
                <>
                  {items.length === 0 ? (
                    <EmptyState>{t("暂无兑换记录")}</EmptyState>
                  ) : (
                    <ul className="grid divide-y">
                      {items.map((record) => (
                        <RecordItem key={record.id} record={record} />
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
          </CardContent>
        </Card>
      </div>
    </>
  )
}

type Step =
  // returned 表示从其他步骤返回
  | { kind: "enter"; code: string; returned?: true }
  | { kind: "confirm"; code: string; offer: GiftOffer }
  | { kind: "done"; result: GiftResult }

function Redeem({ onRedeemed }: { onRedeemed: () => void }) {
  const [step, setStep] = useState<Step>({ kind: "enter", code: "" })
  const { pending, error, setError, run } = useAction()

  switch (step.kind) {
    case "enter":
      return (
        <StepCard key={step.kind} title={t("兑换礼品卡")} focus={step.returned}>
          <form
            className="grid gap-4"
            onSubmit={(event) => {
              event.preventDefault()
              const code = new FormValues(event.currentTarget).text("code")
              void run(async () => {
                const offer = await giftCardsApi.check(code)
                setStep({ kind: "confirm", code, offer })
              })
            }}
          >
            <InputField
              label={t("兑换码")}
              name="code"
              className="font-mono uppercase placeholder:normal-case"
              autoComplete="off"
              autoCapitalize="characters"
              spellCheck={false}
              maxLength={64}
              defaultValue={step.code}
              required
            />
            <FormError>{error}</FormError>
            <Button type="submit" disabled={pending}>
              {pending ? t("查询中…") : t("查看奖励")}
            </Button>
          </form>
        </StepCard>
      )
    case "confirm":
      return (
        <StepCard
          key={step.kind}
          title={step.offer.name}
          look={step.offer}
          focus
        >
          <Offer offer={step.offer} />
          <FormError>{error}</FormError>
          <div className="flex justify-end gap-2">
            <Button
              variant="outline"
              className="max-sm:flex-1"
              disabled={pending}
              onClick={() => {
                setError(undefined)
                setStep({ kind: "enter", code: step.code, returned: true })
              }}
            >
              {t("返回")}
            </Button>
            <Button
              className="max-sm:flex-1"
              disabled={pending}
              onClick={() =>
                void run(async () => {
                  const result = await giftCardsApi.redeem(step.code)
                  setStep({ kind: "done", result })
                  onRedeemed()
                })
              }
            >
              {pending ? t("兑换中…") : t("确认兑换")}
            </Button>
          </div>
        </StepCard>
      )
    case "done":
      return (
        <StepCard
          key={step.kind}
          title={t("兑换成功")}
          look={step.result}
          focus
        >
          <section className="grid gap-2">
            <h3 className="text-muted-foreground">{t("你已获得")}</h3>
            <Rewards record={step.result} />
          </section>
          <Button
            variant="outline"
            onClick={() => setStep({ kind: "enter", code: "", returned: true })}
          >
            {t("继续兑换")}
          </Button>
        </StepCard>
      )
    default:
      return step satisfies never
  }
}

// 换到下一步时原来的按钮消失，由标题接住焦点并读出
const focusOnMount = (element: HTMLElement | null) => element?.focus()

function StepCard({
  title,
  look,
  focus = false,
  children,
}: {
  title: string
  look?: GiftLook
  focus?: boolean
  children: ReactNode
}) {
  return (
    <Card data-theme={look?.theme_color || undefined}>
      {look && <Banner look={look} />}
      <CardHeader>
        <CardTitle className="min-w-0 wrap-anywhere">
          <h2
            tabIndex={-1}
            ref={focus ? focusOnMount : undefined}
            className="outline-none"
          >
            <bdi>{title}</bdi>
          </h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">{children}</CardContent>
    </Card>
  )
}

// 卡片顶部的主题色、背景图和图标，不承载文字
function Banner({ look }: { look: GiftLook }) {
  const [iconFailed, setIconFailed] = useState(false)
  const [backgroundFailed, setBackgroundFailed] = useState(false)
  const icon = !iconFailed && look.icon_url
  const background = !backgroundFailed && look.background_url
  if (!icon && !background && !look.theme_color) return null
  return (
    <div className="relative -mt-(--card-spacing) flex h-24 items-center overflow-hidden bg-primary px-(--card-spacing)">
      {background && (
        <img
          src={background}
          onError={() => setBackgroundFailed(true)}
          alt=""
          referrerPolicy="no-referrer"
          className="absolute inset-0 size-full object-cover"
        />
      )}
      {icon && (
        <span className="relative size-14 rounded-xl bg-card p-2 ring-1 ring-foreground/10">
          <img
            src={icon}
            onError={() => setIconFailed(true)}
            alt=""
            referrerPolicy="no-referrer"
            className="size-full object-contain"
          />
        </span>
      )}
    </div>
  )
}

function Offer({ offer }: { offer: GiftOffer }) {
  const { plan, reward, pool } = offer
  const fixed = plan !== null || Object.values(reward).some(Boolean)
  return (
    <>
      {offer.bonus_percent > 100 && (
        <p>
          <Badge tone="good">
            {t("节日奖励 {{rate}}", { rate: Rate.format(offer.bonus_percent) })}
          </Badge>
        </p>
      )}
      {offer.description && (
        <p className="wrap-anywhere whitespace-pre-line text-muted-foreground">
          {offer.description}
        </p>
      )}
      {fixed && (
        <section className="grid gap-2">
          <h3 className="text-muted-foreground">{t("兑换后获得")}</h3>
          <div className="text-base font-medium">
            <GiftRewardList reward={reward} plan={plan ?? undefined} />
          </div>
        </section>
      )}
      {plan && (
        <Details
          items={[
            [t("流量"), Traffic.format(plan.traffic_limit)],
            [t("限速"), Limit.speed(plan.speed_limit)],
            [t("设备数"), Limit.devices(plan.device_limit)],
          ]}
        />
      )}
      {pool.length > 0 && (
        <section className="grid gap-2">
          <h3 className="text-muted-foreground">
            {fixed ? t("另外随机获得其中一项") : t("随机获得其中一项")}
          </h3>
          <ul className="grid gap-2 sm:grid-cols-2">
            {pool.map((reward, index) => (
              <li key={index} className="min-w-0 rounded-lg border px-3 py-2">
                <GiftRewardList reward={reward} />
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  )
}

function Rewards({
  record,
}: {
  record: Pick<GiftResult, "reward" | "plan_name" | "plan_days">
}) {
  const { reward, plan_name, plan_days } = record
  return (
    <GiftRewardList
      reward={reward}
      plan={plan_name ? { name: plan_name, days: plan_days } : undefined}
    />
  )
}

function RecordItem({ record }: { record: GiftRecord }) {
  return (
    <li className="grid gap-2 py-3 first:pt-0 last:pb-0">
      <p className="font-medium wrap-anywhere">
        <bdi>{record.name}</bdi>
      </p>
      <Rewards record={record} />
      <p className="flex flex-wrap justify-between gap-x-4 gap-y-1 text-muted-foreground">
        <DateTimeText iso={record.created_at} />
        <span>
          {t("兑换码尾号 {{suffix}}", { suffix: record.code_suffix })}
        </span>
      </p>
    </li>
  )
}
