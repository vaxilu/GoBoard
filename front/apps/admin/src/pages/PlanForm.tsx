import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog, FormModal } from "@goboard/shared/components/dialog"
import {
  CheckboxField,
  InputField,
  MoneyField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import {
  MarkdownField,
  type MarkdownTool,
} from "@goboard/shared/components/markdown-field"
import { PlanDescriptionView } from "@goboard/shared/components/plan-description"
import { TagsField } from "@goboard/shared/components/tags-field"
import {
  periodNames,
  periods,
  type Period,
} from "@goboard/shared/lib/billing"
import { FormValues } from "@goboard/shared/lib/form-values"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Traffic } from "@goboard/shared/lib/units"
import {
  ArrowUpDown,
  FileText,
  Gauge,
  MonitorSmartphone,
  RotateCcw,
} from "lucide-react"
import { useRef, useState } from "react"

import { groupsApi, type Group } from "../api/groups"
import { plansApi, type Plan, type PlanInput } from "../api/plans"
import { resetMethods, type ResetMethod } from "../reset-methods"

const priceField = (period: Period) => `price_${period}`

function readPrices(values: FormValues): PlanInput["prices"] {
  const prices: PlanInput["prices"] = {}
  for (const period of periods) {
    const cents = values.cents(priceField(period))
    if (cents !== null) prices[period] = cents
  }
  return prices
}

// 描述中的变量用到的字段
function readDescribed(
  values: FormValues
): Pick<
  PlanInput,
  | "traffic_limit"
  | "speed_limit"
  | "device_limit"
  | "reset_method"
  | "description"
> {
  return {
    traffic_limit: values.gigabytes("traffic_limit"),
    speed_limit: values.optionalNumber("speed_limit"),
    device_limit: values.optionalNumber("device_limit"),
    reset_method: values.raw("reset_method") as ResetMethod,
    description: values.text("description"),
  }
}

const months: Partial<Record<Period, number>> = {
  quarterly: 3,
  half_yearly: 6,
  yearly: 12,
  two_yearly: 24,
  three_yearly: 36,
}

// 按月付价格乘以月数填写其他周期，月付价格无效时提示
function fillPrices(form: HTMLFormElement) {
  const input = (period: Period) =>
    form.elements.namedItem(priceField(period)) as HTMLInputElement
  const monthly = input("monthly")
  if (monthly.value.trim() === "") return monthly.focus()
  if (!monthly.reportValidity()) return
  const cents = Money.parse(monthly.value.trim())!
  for (const [period, count] of Object.entries(months)) {
    input(period as Period).value = Money.toInput(cents * count)
  }
}

// 插入描述的模板与变量，变量显示为套餐当前的设置
function descriptionTools(): MarkdownTool[] {
  const lines = [
    t("流量 {{value}} GB", { value: "{{transfer}}" }),
    t("限速 {{value}} Mbps", { value: "{{speed}}" }),
    t("同时在线设备 {{value}} 台", { value: "{{devices}}" }),
    t("流量重置：{{value}}", { value: "{{reset_method}}" }),
  ]
  return [
    {
      label: msg("插入模板"),
      icon: FileText,
      before: lines.map((line) => `- ${line}\n`).join(""),
    },
    { label: msg("流量"), icon: ArrowUpDown, before: "{{transfer}}" },
    { label: msg("限速"), icon: Gauge, before: "{{speed}}" },
    { label: msg("设备数"), icon: MonitorSmartphone, before: "{{devices}}" },
    { label: msg("流量重置"), icon: RotateCcw, before: "{{reset_method}}" },
  ]
}

function GroupField({
  groups,
  defaultValue,
}: {
  groups: Group[]
  defaultValue?: number
}) {
  const [created, setCreated] = useState<Pick<Group, "id" | "name">[]>([])
  const [value, setValue] = useState(String(defaultValue ?? ""))
  const [creating, setCreating] = useState(false)
  const options = [...groups, ...created]

  return (
    <div className="flex min-w-0 items-end gap-2">
      <SelectField
        fieldClassName="flex-1"
        label={t("权限组", { context: "item" })}
        name="group_id"
        value={value}
        onChange={({ target }) => setValue(target.value)}
        required
      >
        <option value="" disabled>
          {options.length === 0 ? t("请先新建权限组") : t("请选择")}
        </option>
        {options.map((group) => (
          <option key={group.id} value={group.id}>
            {group.name}
          </option>
        ))}
      </SelectField>
      <Button
        variant="outline"
        aria-label={t("新建权限组")}
        onClick={() => setCreating(true)}
      >
        {t("新建")}
      </Button>
      {creating && (
        <FormModal
          title={t("新建权限组")}
          onClose={() => setCreating(false)}
          onSubmit={async (values) => {
            const name = values.text("name")
            const { id } = await groupsApi.create({ name })
            setCreated([...created, { id, name }])
            setValue(String(id))
            setCreating(false)
          }}
        >
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("名称")}
            name="name"
            maxLength={64}
            required
          />
        </FormModal>
      )}
    </div>
  )
}

export function PlanForm({
  plan,
  editing,
  name,
  sort,
  groups,
  onDone,
  onClose,
}: {
  // 表单的初始内容
  plan?: Plan
  // 要修改的套餐，不传则新建
  editing?: Plan
  name: string
  sort: number
  groups: Group[]
  onDone: () => void
  onClose: () => void
}) {
  const description = useRef<HTMLDivElement>(null)
  // 已勾选同步、等待确认的内容
  const [syncing, setSyncing] = useState<PlanInput>()

  return (
    <FormModal
      title={editing ? t("编辑套餐") : t("新建套餐")}
      onClose={onClose}
      onSubmit={async (values) => {
        const input: PlanInput = {
          name: values.text("name"),
          group_id: values.number("group_id"),
          ...readDescribed(values),
          prices: readPrices(values),
          visible: values.checked("visible"),
          sellable: values.checked("sellable"),
          renewable: values.checked("renewable"),
          capacity: values.optionalNumber("capacity"),
          tags: values.list("tags"),
          sort,
        }
        if (values.checked("sync_users")) {
          setSyncing(input)
          return
        }
        if (editing) await plansApi.save(editing.id, input, false)
        else await plansApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        defaultValue={name}
        maxLength={64}
        required
      />
      <GroupField groups={groups} defaultValue={plan?.group_id} />
      <InputField
        label={t("流量")}
        name="traffic_limit"
        type="number"
        inputMode="decimal"
        min={0}
        max={2 ** 30}
        step="any"
        suffix={t("GB")}
        defaultValue={plan && Traffic.toGigabytes(plan.traffic_limit)}
        required
      />
      <SelectField
        label={t("流量重置")}
        name="reset_method"
        defaultValue={plan?.reset_method ?? "system"}
      >
        {Object.entries(resetMethods).map(([value, label]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      <InputField
        label={t("限速")}
        name="speed_limit"
        type="number"
        inputMode="numeric"
        min={1}
        suffix={t("Mbps")}
        placeholder={t("不限")}
        defaultValue={plan?.speed_limit ?? ""}
      />
      <InputField
        label={t("设备数")}
        name="device_limit"
        type="number"
        inputMode="numeric"
        min={1}
        suffix={t("台")}
        placeholder={t("不限")}
        defaultValue={plan?.device_limit ?? ""}
      />
      <InputField
        label={t("人数上限")}
        name="capacity"
        type="number"
        inputMode="numeric"
        min={0}
        suffix={t("人")}
        placeholder={t("不限")}
        defaultValue={plan?.capacity ?? ""}
      />
      {periods.map((period) => (
        <MoneyField
          key={period}
          label={t("{{period}}价格", { period: t(periodNames[period]) })}
          name={priceField(period)}
          placeholder={t("不出售")}
          defaultCents={plan?.prices[period]}
        />
      ))}
      <Button
        variant="outline"
        className="h-auto min-h-11 whitespace-normal sm:col-span-2 sm:justify-self-start compact:min-h-9"
        onClick={(event) => fillPrices(event.currentTarget.form!)}
      >
        {t("按月付价格填写其他周期")}
      </Button>
      <SwitchField
        label={t("显示")}
        name="visible"
        defaultChecked={plan?.visible ?? true}
      />
      <SwitchField
        label={t("允许购买")}
        name="sellable"
        defaultChecked={plan?.sellable ?? true}
      />
      <SwitchField
        label={t("允许续费")}
        name="renewable"
        defaultChecked={plan?.renewable ?? true}
      />
      {editing && (
        <CheckboxField
          label={t("将额度、限速和设备数同步给现有用户")}
          name="sync_users"
        />
      )}
      <TagsField
        fieldClassName="sm:col-span-2"
        label={t("标签")}
        name="tags"
        defaultValues={plan?.tags}
      />
      <div ref={description} className="min-w-0 sm:col-span-2">
        <MarkdownField
          label={t("描述")}
          name="description"
          maxLength={10_000}
          rows={8}
          defaultValue={plan?.description}
          tools={descriptionTools()}
          renderPreview={(body) => (
            <PlanDescriptionView
              plan={{
                ...readDescribed(
                  new FormValues(description.current!.closest("form")!)
                ),
                description: body,
              }}
            />
          )}
        />
      </div>
      {editing && syncing && (
        <ConfirmDialog
          title={t("同步给现有用户？")}
          description={t(
            "{{name}} 的 {{count}} 位用户，额度、限速和设备数都将改为套餐的设置，单独调整过的也会覆盖。",
            { name: editing.name, count: editing.user_count }
          )}
          confirmLabel={t("保存并同步")}
          onClose={() => setSyncing(undefined)}
          onConfirm={async () => {
            await plansApi.save(editing.id, syncing, true)
            onDone()
          }}
        />
      )}
    </FormModal>
  )
}
