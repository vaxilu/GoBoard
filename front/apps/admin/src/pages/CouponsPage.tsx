import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  DateTimeField,
  InputField,
  MoneyField,
  MultiSelectField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { Badge, type Tone } from "@goboard/shared/components/status-badge"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import {
  periodNames,
  periods,
  type Period,
} from "@goboard/shared/lib/billing"
import type { FormValues } from "@goboard/shared/lib/form-values"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState } from "react"

import { newRequestId } from "../api/client"
import {
  couponsApi,
  type Coupon,
  type CouponInput,
  type CouponStatus,
  type CouponType,
} from "../api/coupons"
import { plansApi, type Plan } from "../api/plans"
import { useListParams } from "../use-list-params"
import { CopyableCode } from "./CopyableCode"
import { PlansField } from "./PlansField"
import { QuickExpiryField } from "./QuickExpiryField"
import { VisibleSwitch } from "./VisibleSwitch"

const couponTypes: Record<CouponType, string> = {
  amount: msg("减免金额"),
  percent: msg("减免比例"),
}

const statuses: Record<CouponStatus, { tone: Tone; label: string }> = {
  available: { tone: "good", label: msg("可使用") },
  upcoming: { tone: "warning", label: msg("未开始") },
  expired: { tone: "warning", label: msg("已过期") },
  used: { tone: "neutral", label: msg("已用完") },
  disabled: { tone: "neutral", label: msg("已停用") },
}

type CouponDialog =
  { kind: "create" | "generate" } | { kind: "edit" | "delete"; coupon: Coupon }

export function CouponsPage() {
  const { params, page, sort, setPage, setFilter, setSort } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    type: params.get("type") ?? "",
    status: params.get("status") ?? "",
  }
  const query = { ...filter, sort: params.get("sort") ?? "" }
  const coupons = useQuery(
    (signal) => couponsApi.list(page, query, signal),
    JSON.stringify([page, query])
  )
  const plans = useQuery((signal) => plansApi.list(signal), "", { retry: true })
  const [dialog, setDialog] = useState<CouponDialog>()
  const close = () => setDialog(undefined)

  return (
    <>
      <PageHeader title={t("优惠券")}>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            disabled={!plans.data}
            onClick={() => setDialog({ kind: "generate" })}
          >
            {t("批量生成")}
          </Button>
          <Button
            disabled={!plans.data}
            onClick={() => setDialog({ kind: "create" })}
          >
            {t("新建优惠券")}
          </Button>
        </div>
      </PageHeader>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem_12rem]"
        count={[filter.type, filter.status].filter(Boolean).length}
        search={
          <SearchForm
            label={t("名称或券码")}
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        <SelectField
          label={t("类型")}
          value={filter.type}
          onChange={({ target }) => setFilter("type", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(couponTypes).map(([value, label]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("状态")}
          value={filter.status}
          onChange={({ target }) => setFilter("status", target.value)}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(statuses).map(([value, { label }]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      <QueryView query={coupons}>
        {({ items, total }) => (
          <>
            <DataList
              name="coupons"
              label={t("优惠券")}
              rows={items}
              rowKey={(coupon) => coupon.id}
              empty={
                Object.values(filter).some(Boolean)
                  ? t("没有符合条件的优惠券")
                  : t("暂无优惠券")
              }
              sort={sort}
              onSort={setSort}
              columns={[
                {
                  header: t("名称"),
                  key: "name",
                  sortable: true,
                  cell: (coupon) => <bdi>{coupon.name}</bdi>,
                },
                {
                  header: t("券码"),
                  key: "code",
                  cell: ({ code }) => <CopyableCode code={code} />,
                },
                {
                  header: t("减免"),
                  key: "value",
                  cell: ({ type, value }) =>
                    type === "amount"
                      ? Money.format(value)
                      : I18n.percent(value / 100),
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: ({ status }) => (
                    <Badge tone={statuses[status].tone}>
                      {t(statuses[status].label)}
                    </Badge>
                  ),
                },
                {
                  header: t("启用"),
                  key: "enabled",
                  cell: (coupon) => (
                    <VisibleSwitch
                      name={coupon.name}
                      label={t("启用 {{name}}", { name: coupon.name })}
                      visible={coupon.enabled}
                      onChange={async (enabled) => {
                        await couponsApi.setEnabled(coupon.id, enabled)
                        coupons.reload()
                      }}
                    />
                  ),
                },
                {
                  header: t("已用次数"),
                  key: "used_count",
                  sortable: true,
                  cell: ({ used_count, max_uses }) =>
                    max_uses === null
                      ? I18n.number(used_count)
                      : `${I18n.number(used_count)} / ${I18n.number(max_uses)}`,
                },
                {
                  header: t("有效期"),
                  key: "ends_at",
                  sortable: true,
                  cell: (coupon) => (
                    <Validity from={coupon.starts_at} to={coupon.ends_at} />
                  ),
                },
                {
                  header: t("适用范围"),
                  key: "scope",
                  long: true,
                  cell: (coupon) => (
                    <Scope coupon={coupon} plans={plans.data ?? []} />
                  ),
                },
                {
                  header: t("创建时间"),
                  key: "created_at",
                  hidden: true,
                  sortable: true,
                  cell: (coupon) => <DateTimeText iso={coupon.created_at} />,
                },
              ]}
              actions={(coupon) => (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={t("编辑 {{name}}", { name: coupon.name })}
                    disabled={!plans.data}
                    onClick={() => setDialog({ kind: "edit", coupon })}
                  >
                    {t("编辑")}
                  </Button>
                  <ActionMenu
                    label={t("更多操作 {{name}}", { name: coupon.name })}
                    actions={[
                      {
                        label: t("删除"),
                        destructive: true,
                        onSelect: () => setDialog({ kind: "delete", coupon }),
                      },
                    ]}
                  />
                </>
              )}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {dialog && (
        <CouponDialogs
          dialog={dialog}
          plans={plans.data ?? []}
          onDone={() => {
            close()
            coupons.reload()
          }}
          onClose={close}
        />
      )}
    </>
  )
}

function Validity({ from, to }: { from: string | null; to: string | null }) {
  if (from === null && to === null) return t("长期有效")
  return (
    <ul>
      {from !== null && (
        <li>
          {t("开始")} <DateTimeText iso={from} />
        </li>
      )}
      {to !== null && (
        <li>
          {t("结束")} <DateTimeText iso={to} />
        </li>
      )}
    </ul>
  )
}

function Scope({ coupon, plans }: { coupon: Coupon; plans: Plan[] }) {
  const { plan_ids, periods } = coupon
  if (plan_ids.length === 0 && periods.length === 0) return t("不限")
  return (
    <ul className="grid gap-1">
      {plan_ids.map((id) => (
        <li key={id}>
          <bdi>
            {plans.find((plan) => plan.id === id)?.name ??
              t("已删除的套餐 {{id}}", { id })}
          </bdi>
        </li>
      ))}
      {periods.map((period) => (
        <li key={period}>{t(periodNames[period])}</li>
      ))}
    </ul>
  )
}

function CouponDialogs({
  dialog,
  ...props
}: {
  dialog: CouponDialog
  plans: Plan[]
  onDone: () => void
  onClose: () => void
}) {
  switch (dialog.kind) {
    case "create":
      return <CouponForm {...props} />
    case "generate":
      return <CouponForm generate {...props} />
    case "edit":
      return <CouponForm coupon={dialog.coupon} {...props} />
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除优惠券“{{name}}”？", { name: dialog.coupon.name })}
          description={t("删除后无法恢复，已使用它的订单不受影响。")}
          confirmLabel={t("删除")}
          onClose={props.onClose}
          onConfirm={async () => {
            await couponsApi.delete(dialog.coupon.id)
            props.onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}

function CouponForm({
  coupon,
  generate = false,
  plans,
  onDone,
  onClose,
}: {
  // 要修改的优惠券，不传则新建
  coupon?: Coupon
  // 批量生成
  generate?: boolean
  plans: Plan[]
  onDone: () => void
  onClose: () => void
}) {
  const [type, setType] = useState<CouponType>(coupon?.type ?? "amount")
  const [requestId] = useState(newRequestId)

  const read = (values: FormValues): CouponInput => ({
    code: values.text("code"),
    name: values.text("name"),
    type,
    value:
      type === "amount" ? (values.cents("value") ?? 0) : values.number("value"),
    enabled: values.checked("enabled"),
    max_uses: values.optionalNumber("max_uses"),
    max_per_user: values.optionalNumber("max_per_user"),
    plan_ids: values.list("plan_ids").map(Number),
    periods: values.list("periods") as Period[],
    starts_at: values.dateTime("starts_at", coupon?.starts_at),
    ends_at: values.dateTime("ends_at", coupon?.ends_at),
  })

  return (
    <FormModal
      title={
        generate
          ? t("批量生成优惠券")
          : coupon
            ? t("编辑优惠券")
            : t("新建优惠券")
      }
      submitLabel={generate ? t("生成并下载") : undefined}
      onClose={onClose}
      onSubmit={async (values) => {
        const input = read(values)
        if (generate) {
          await couponsApi.generate(input, values.number("count"), requestId)
          Toast.success(t("已生成"))
        } else if (coupon) await couponsApi.update(coupon.id, input)
        else await couponsApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        maxLength={64}
        defaultValue={coupon?.name}
        required
      />
      {generate ? (
        <InputField
          label={t("生成数量")}
          name="count"
          type="number"
          inputMode="numeric"
          min={1}
          max={500}
          required
        />
      ) : (
        <InputField
          label={t("券码")}
          name="code"
          className="font-mono uppercase placeholder:font-sans placeholder:normal-case"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          pattern="\s*[A-Za-z0-9_\-]{4,32}\s*"
          title={t("4 到 32 位字母、数字、下划线或连字符")}
          placeholder={t("留空自动生成")}
          defaultValue={coupon?.code}
          required={coupon !== undefined}
        />
      )}
      <SelectField
        label={t("类型")}
        value={type}
        onChange={({ target }) => setType(target.value as CouponType)}
      >
        {Object.entries(couponTypes).map(([value, label]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      {type === "amount" ? (
        <MoneyField
          key={type}
          label={t("减免金额")}
          name="value"
          defaultCents={coupon?.type === type ? coupon.value : undefined}
          required
        />
      ) : (
        <InputField
          key={type}
          label={t("减免比例")}
          name="value"
          type="number"
          inputMode="numeric"
          min={1}
          max={100}
          suffix="%"
          defaultValue={coupon?.type === type ? coupon.value : undefined}
          required
        />
      )}
      <InputField
        label={t("总次数")}
        name="max_uses"
        type="number"
        inputMode="numeric"
        min={1}
        max={1_000_000_000}
        placeholder={t("不限")}
        defaultValue={coupon?.max_uses ?? ""}
      />
      <InputField
        label={t("每人次数")}
        name="max_per_user"
        type="number"
        inputMode="numeric"
        min={1}
        max={1_000_000_000}
        placeholder={t("不限")}
        defaultValue={coupon?.max_per_user ?? ""}
      />
      <DateTimeField
        label={t("开始时间")}
        name="starts_at"
        defaultIso={coupon?.starts_at}
      />
      <QuickExpiryField
        label={t("结束时间")}
        name="ends_at"
        defaultIso={coupon?.ends_at}
      />
      <PlansField
        label={t("限定套餐（不选则不限）")}
        name="plan_ids"
        plans={plans}
        defaultValues={coupon?.plan_ids}
      />
      <MultiSelectField
        label={t("限定周期（不选则不限）")}
        name="periods"
        options={periods.map((period) => ({
          value: period,
          label: t(periodNames[period]),
        }))}
        defaultValues={coupon?.periods}
      />
      <SwitchField
        label={t("启用")}
        name="enabled"
        defaultChecked={coupon?.enabled ?? true}
      />
    </FormModal>
  )
}
