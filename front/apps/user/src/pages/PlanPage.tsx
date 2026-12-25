import { Button, buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { FormError, InputField } from "@goboard/shared/components/fields"
import { OrderAmountDetails } from "@goboard/shared/components/order"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { periodNames, type Period } from "@goboard/shared/lib/billing"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useMemo, useRef, useState, type ReactNode, type Ref } from "react"
import { Link, useNavigate, useParams, useSearchParams } from "react-router"

import { ordersApi, type OrderPreview } from "../api/orders"
import { plansApi, type Plan } from "../api/plans"
import { PlanPeriods } from "../plan-periods"
import { PlanInfo, unavailableReasons } from "../PlanInfo"
import { UnfinishedOrderNotice, useUnfinishedOrder } from "../UnfinishedOrder"

export function PlanPage() {
  const id = Number(useParams().id)
  const plan = useQuery((signal) => plansApi.get(id, signal), String(id))
  const orderable = !plan.data || PlanPeriods.orderable(plan.data).length > 0

  return (
    <>
      <PageHeader title={orderable ? t("确认订单") : t("套餐详情")}>
        <Link to="/plans" className={buttonVariants({ variant: "outline" })}>
          {t("其他套餐")}
        </Link>
      </PageHeader>
      <QueryView query={plan}>
        {(plan) =>
          orderable ? (
            <Checkout plan={plan} />
          ) : (
            <div className="grid items-start gap-4 md:grid-cols-2">
              <EmptyState>
                {t(
                  unavailableReasons[
                    plan.availability === "available"
                      ? "not_for_sale"
                      : plan.availability
                  ]
                )}
              </EmptyState>
              <PlanCard plan={plan} />
            </div>
          )
        }
      </QueryView>
    </>
  )
}

function PlanCard({ plan }: { plan: Plan }) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="min-w-0 wrap-anywhere">
          <h2>
            <bdi>{plan.name}</bdi>
          </h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <PlanInfo plan={plan} />
      </CardContent>
    </Card>
  )
}

// 金额与实际使用的券码。券码不可用时 coupon 为空，按不使用优惠券计算
interface CouponQuote {
  quote: OrderPreview
  coupon: string
  couponError?: string
}

async function previewWithCoupon(
  planId: number,
  period: Period,
  coupon: string
): Promise<CouponQuote> {
  try {
    return { quote: await ordersApi.preview(planId, period, coupon), coupon }
  } catch (reason) {
    if (
      coupon === "" ||
      !(reason instanceof ApiError) ||
      !["invalid_coupon", "rate_limited"].includes(reason.code)
    ) {
      throw reason
    }
    return {
      quote: await ordersApi.preview(planId, period, ""),
      coupon: "",
      couponError: reason.message,
    }
  }
}

function Checkout({ plan }: { plan: Plan }) {
  const [params] = useSearchParams()
  const [chosen, setChosen] = useState(params.get("period"))
  const periods = PlanPeriods.orderable(plan)
  const period = periods.find((period) => period === chosen) ?? periods[0]!
  const unfinished = useUnfinishedOrder()
  // 输入的券码，更换周期后重新校验
  const [coupon, setCoupon] = useState("")
  // 没有点“使用”就提交时，先校验券码，在此提示结果，由用户确认金额后再提交
  const couponInput = useRef<HTMLInputElement>(null)
  const announcing = useRef(false)
  const preview = useQuery(async () => {
    const result = await previewWithCoupon(plan.id, period, coupon)
    if (announcing.current) {
      announcing.current = false
      if (result.couponError) Toast.error(result.couponError)
      else Toast.success(t("已使用优惠券，请确认金额后提交"))
    }
    return result
  }, `${plan.id} ${period} ${coupon}`)
  const navigate = useNavigate()
  const { pending, error, setError, run } = useAction()
  const [confirming, setConfirming] = useState(false)
  // 网络超时后再次提交时使用同一个键，不会产生两个订单；换了套餐、周期或优惠券就是另一次下单
  const idempotencyKey = useMemo(ordersApi.newKey, [plan.id, period, coupon])
  const quote = preview.data?.quote

  async function submit() {
    const { type, price, coupon_discount, user_discount, surplus_amount } =
      quote!
    try {
      const { order_no } = await ordersApi.create({
        plan_id: plan.id,
        period,
        coupon_code: preview.data!.coupon,
        expected: {
          type,
          price,
          coupon_discount,
          user_discount,
          surplus_amount,
        },
        idempotency_key: idempotencyKey,
      })
      await navigate(`/orders/${order_no}`)
    } catch (reason) {
      if (
        !(reason instanceof ApiError) ||
        !["quote_changed", "invalid_coupon"].includes(reason.code)
      ) {
        throw reason
      }
      setConfirming(false)
      preview.reload()
      setError(reason.message)
    }
  }

  const button = (
    <Button
      className="shrink-0"
      disabled={
        !quote || unfinished !== undefined || pending || preview.pending
      }
      onClick={() => {
        const typed = couponInput.current?.value.trim() ?? ""
        if (typed && typed !== coupon) {
          announcing.current = true
          setCoupon(typed)
        } else if (quote!.type === "change") setConfirming(true)
        else void run(submit)
      }}
    >
      {pending ? t("提交中…") : t("提交订单")}
    </Button>
  )

  return (
    <>
      <div className="grid items-start gap-4 md:grid-cols-2">
        <div className="grid min-w-0 gap-4">
          {unfinished && <UnfinishedOrderNotice order={unfinished} />}
          <PeriodChoice
            plan={plan}
            periods={periods}
            value={period}
            onChange={setChosen}
          />
          <Card>
            <CardHeader>
              <CardTitle>
                <h2>{t("金额明细")}</h2>
              </CardTitle>
            </CardHeader>
            <CardContent className="grid gap-4">
              <CouponField
                inputRef={couponInput}
                code={coupon}
                applied={!!preview.data?.coupon}
                error={preview.data?.couponError}
                pending={preview.pending}
                onChange={(code) => {
                  if (code === "" && coupon === "") return
                  setError(undefined)
                  if (code === coupon) preview.reload()
                  else setCoupon(code)
                }}
              />
              <QueryView query={preview}>
                {({ quote }) => (
                  <div className="grid gap-4">
                    <OrderAmountDetails order={quote} />
                    <Outcome quote={quote} />
                    <FormError>{error}</FormError>
                    <div className="grid max-sm:hidden">{button}</div>
                  </div>
                )}
              </QueryView>
            </CardContent>
          </Card>
        </div>
        <PlanCard plan={plan} />
      </div>
      {/* 手机上固定在底部导航上方 */}
      <div className="sticky bottom-[calc(3.5rem+env(safe-area-inset-bottom))] z-10 -mx-4 mt-4 flex items-center justify-between gap-3 border-t bg-background px-4 py-2 sm:hidden">
        <p className="min-w-0 wrap-anywhere">
          <span className="block text-xs text-muted-foreground">
            {t("应付金额")}
          </span>
          <span className="text-lg font-semibold tabular-nums">
            {quote ? Money.format(quote.total_amount) : "—"}
          </span>
        </p>
        {button}
      </div>
      {confirming && quote && (
        <ConfirmDialog
          title={t("更换套餐？")}
          description={changeDescription(plan, period, quote)}
          confirmLabel={t("更换")}
          onConfirm={submit}
          onClose={() => setConfirming(false)}
        />
      )}
    </>
  )
}

function CouponField({
  inputRef,
  code,
  applied,
  error,
  pending,
  onChange,
}: {
  // 券码可用时没有输入框
  inputRef: Ref<HTMLInputElement>
  code: string
  // 券码可用，已计入金额
  applied: boolean
  error?: string
  pending: boolean
  // 传入空串时不再使用优惠券
  onChange: (code: string) => void
}) {
  if (applied) {
    return (
      <div className="flex items-center justify-between gap-3 border-b pb-4">
        <p className="min-w-0 wrap-anywhere">
          {t("已使用优惠券")}{" "}
          <bdi className="font-mono font-medium">{code}</bdi>
        </p>
        <Button
          variant="outline"
          className="shrink-0"
          disabled={pending}
          onClick={() => onChange("")}
        >
          {t("移除")}
        </Button>
      </div>
    )
  }
  return (
    <form
      className="grid gap-2 border-b pb-4"
      onSubmit={(event) => {
        event.preventDefault()
        onChange(new FormValues(event.currentTarget).text("coupon"))
      }}
    >
      <div className="flex items-end gap-2">
        <InputField
          ref={inputRef}
          fieldClassName="flex-1"
          label={t("优惠券", { context: "item" })}
          name="coupon"
          className="font-mono uppercase placeholder:font-sans placeholder:normal-case"
          placeholder={t("输入券码")}
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          maxLength={64}
          defaultValue={code}
          aria-invalid={error ? true : undefined}
        />
        <Button type="submit" variant="outline" disabled={pending}>
          {t("使用")}
        </Button>
      </div>
      <FormError>{error}</FormError>
    </form>
  )
}

function changeDescription(
  plan: Plan,
  period: Period,
  { surplus_amount, surplus_credit }: OrderPreview
): string {
  const values = {
    name: `${plan.name} · ${t(periodNames[period])}`,
    surplus: Money.format(surplus_amount),
    credit: Money.format(surplus_credit),
  }
  if (surplus_amount === 0) {
    return t(
      "开通后当前套餐立即替换为“{{name}}”，剩余的时间和流量不再保留，也没有可以折抵的金额。",
      values
    )
  }
  if (surplus_credit === 0) {
    return t(
      "开通后当前套餐立即替换为“{{name}}”，剩余价值 {{surplus}} 用于抵扣本次金额。",
      values
    )
  }
  return t(
    "开通后当前套餐立即替换为“{{name}}”，剩余价值 {{surplus}} 用于抵扣本次金额，其中 {{credit}} 存入余额。",
    values
  )
}

function PeriodChoice({
  plan,
  periods,
  value,
  onChange,
}: {
  plan: Plan
  periods: Period[]
  value: Period
  onChange: (period: Period) => void
}) {
  return (
    <Card>
      <CardContent>
        <fieldset className="min-w-0">
          <legend className="mb-3 font-heading text-base font-medium">
            {t("选择周期")}
          </legend>
          <div className="grid gap-2 min-[22rem]:grid-cols-2">
            {periods.map((period) => (
              <label
                key={period}
                className="relative grid min-h-11 cursor-pointer gap-1 rounded-lg border border-input p-3 has-checked:border-primary has-checked:bg-primary/5 has-checked:ring-1 has-checked:ring-primary has-focus-visible:ring-3 has-focus-visible:ring-ring/60"
              >
                <input
                  type="radio"
                  name="period"
                  // 覆盖整个选项，便于触摸
                  className="absolute inset-0 cursor-pointer appearance-none rounded-lg text-base outline-none"
                  checked={period === value}
                  onChange={() => onChange(period)}
                />
                <span className="text-muted-foreground">
                  {t(periodNames[period])}
                </span>
                <span className="text-base font-semibold wrap-anywhere tabular-nums">
                  {Money.format(plan.prices[period]!)}
                </span>
              </label>
            ))}
          </div>
        </fieldset>
      </CardContent>
    </Card>
  )
}

// 立即开通后的到期时间与用量
function Outcome({ quote }: { quote: OrderPreview }) {
  return (
    <Details
      items={[
        ...(quote.type === "reset_traffic"
          ? []
          : ([
              [
                t("开通后到期时间"),
                quote.expired_at === null ? (
                  t("长期有效")
                ) : (
                  <DateTimeText iso={quote.expired_at} />
                ),
              ],
            ] as [string, ReactNode][])),
        [t("已用流量"), quote.clears_traffic ? t("清零") : t("保留")],
        [t("账户余额"), Money.format(quote.account_balance)],
      ]}
    />
  )
}
