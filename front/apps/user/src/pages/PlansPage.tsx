import { buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Tabs } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { periodNames, type Period } from "@goboard/shared/lib/billing"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Package } from "lucide-react"
import { Link } from "react-router"

import { plansApi, type Plan } from "../api/plans"
import { PlanInfo, unavailableReasons } from "../PlanInfo"
import { PlanPeriods } from "../plan-periods"

export function PlansPage() {
  const plans = useQuery((signal) => plansApi.list(signal))

  return (
    <>
      <PageHeader title={t("套餐")} />
      <QueryView query={plans}>
        {(plans) => {
          const recurring = plans.filter(
            (plan) => PlanPeriods.recurring(plan).length > 0
          )
          const onetime = plans.filter(
            ({ prices }) => prices.onetime !== undefined
          )
          if (recurring.length === 0 || onetime.length === 0) {
            return <PlanList plans={plans} periods={PlanPeriods.subscription} />
          }
          return (
            <Tabs
              label={t("计费方式")}
              param="type"
              tabs={[
                {
                  value: "all",
                  label: t("全部"),
                  content: () => (
                    <PlanList
                      plans={plans}
                      periods={PlanPeriods.subscription}
                    />
                  ),
                },
                {
                  value: "recurring",
                  label: t("按周期"),
                  content: () => (
                    <PlanList
                      plans={recurring}
                      periods={PlanPeriods.recurring}
                    />
                  ),
                },
                {
                  value: "onetime",
                  label: t("一次性"),
                  content: () => (
                    <PlanList plans={onetime} periods={() => ["onetime"]} />
                  ),
                },
              ]}
            />
          )
        }}
      </QueryView>
    </>
  )
}

function PlanList({
  plans,
  periods,
}: {
  plans: Plan[]
  // 套餐在当前分类下出售的周期
  periods: (plan: Plan) => Period[]
}) {
  if (plans.length === 0) return <EmptyState>{t("暂无套餐")}</EmptyState>
  return (
    <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      {plans.map((plan) => (
        <li key={plan.id} className="min-w-0">
          <PlanCard plan={plan} periods={periods(plan)} />
        </li>
      ))}
    </ul>
  )
}

function PlanCard({ plan, periods }: { plan: Plan; periods: Period[] }) {
  const [period] = periods

  return (
    <Card className={plan.current ? "h-full ring-2 ring-primary" : "h-full"}>
      <CardHeader className="gap-2">
        <CardTitle className="min-w-0 wrap-anywhere">
          <h2 className="flex items-center gap-3 text-lg font-semibold">
            <Package
              aria-hidden
              className="size-10 shrink-0 rounded-xl bg-primary/10 p-2 text-primary"
            />
            <bdi>{plan.name}</bdi>
          </h2>
        </CardTitle>
        {period && (
          <p className="text-muted-foreground">
            <span className="text-2xl font-semibold text-foreground tabular-nums">
              {Money.format(plan.prices[period]!)}
            </span>{" "}
            {t(periodNames[period])}
          </p>
        )}
      </CardHeader>
      <CardContent className="flex flex-1 flex-col justify-between gap-4">
        <PlanInfo plan={plan} />
        <div className="grid gap-2">
          <PurchaseLink plan={plan} period={period} />
          {plan.resettable && (
            <Link
              to={`/plans/${plan.id}?period=reset_traffic`}
              className={buttonVariants({ variant: "outline" })}
            >
              {t("重置流量")}
            </Link>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function PurchaseLink({ plan, period }: { plan: Plan; period?: Period }) {
  if (!period || plan.availability !== "available") {
    const reason = period ? plan.availability : "not_for_sale"
    return (
      <p className="flex min-h-11 items-center justify-center rounded-lg bg-muted px-4 text-center text-muted-foreground compact:min-h-9">
        {reason !== "available" && t(unavailableReasons[reason])}
      </p>
    )
  }
  const { text, name } = PlanPeriods.action(plan, period)
  return (
    <Link
      to={`/plans/${plan.id}?period=${period}`}
      aria-label={name}
      className={buttonVariants()}
    >
      {text}
    </Link>
  )
}
