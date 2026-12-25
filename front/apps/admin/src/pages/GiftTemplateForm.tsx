import { Button } from "@goboard/shared/components/button"
import { FormModal } from "@goboard/shared/components/dialog"
import {
  DateTimeField,
  InputField,
  MoneyField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import type { GiftReward } from "@goboard/shared/components/gift-reward"
import type { FormValues } from "@goboard/shared/lib/form-values"
import { msg, t } from "@goboard/shared/lib/i18n"
import { Traffic } from "@goboard/shared/lib/units"
import { useState, type ReactNode } from "react"

import {
  giftTemplatesApi,
  type GiftPoolItem,
  type GiftRules,
  type GiftTemplate,
  type GiftTemplateInput,
  type GiftType,
} from "../api/gift-cards"
import type { Plan } from "../api/plans"
import { PlansField } from "./PlansField"

export const giftTypes: Record<GiftType, string> = {
  general: msg("通用"),
  plan: msg("赠送套餐"),
  mystery: msg("随机奖励"),
}

const MAX_POOL = 20

// 各份奖励的字段用 prefix 区分
function readReward(values: FormValues, prefix: string): GiftReward {
  return {
    balance: values.cents(`${prefix}balance`) ?? 0,
    traffic: values.gigabytes(`${prefix}traffic`),
    days: values.number(`${prefix}days`),
    devices: values.number(`${prefix}devices`),
    reset_traffic: values.checked(`${prefix}reset_traffic`),
  }
}

function readRules(values: FormValues, original?: GiftRules): GiftRules {
  return {
    new_user_days: values.optionalNumber("new_user_days"),
    paid_users_only: values.checked("paid_users_only"),
    invited_only: values.checked("invited_only"),
    plan_ids: values.list("plan_ids").map(Number),
    excluded_plan_ids: values.list("excluded_plan_ids").map(Number),
    max_per_user: values.optionalNumber("max_per_user"),
    cooldown_hours: values.optionalNumber("cooldown_hours"),
    inviter_percent: values.number("inviter_percent"),
    bonus_percent: values.optionalNumber("bonus_percent"),
    bonus_from: values.dateTime("bonus_from", original?.bonus_from),
    bonus_to: values.dateTime("bonus_to", original?.bonus_to),
  }
}

export function GiftTemplateForm({
  template,
  plans,
  onDone,
  onClose,
}: {
  // 要修改的模板，不传则新建
  template?: GiftTemplate
  plans: Plan[]
  onDone: () => void
  onClose: () => void
}) {
  const [type, setType] = useState<GiftType>(template?.type ?? "general")
  const [pool, setPool] = useState<{ key: number; item?: GiftPoolItem }[]>(
    template?.pool.length
      ? template.pool.map((item, key) => ({ key, item }))
      : [{ key: 0 }]
  )
  const rules = template?.rules

  const read = (values: FormValues): GiftTemplateInput => ({
    name: values.text("name"),
    description: values.text("description"),
    type,
    enabled: values.checked("enabled"),
    plan_id: values.optionalNumber("plan_id"),
    plan_days: values.optionalNumber("plan_days"),
    reward: readReward(values, ""),
    pool:
      type === "mystery"
        ? pool.map(({ key }) => ({
            ...readReward(values, `pool_${key}_`),
            weight: values.number(`pool_${key}_weight`),
          }))
        : [],
    rules: readRules(values, rules),
    sort: values.number("sort"),
    icon_url: values.text("icon_url"),
    background_url: values.text("background_url"),
    theme_color: values.text("theme_color") as GiftTemplateInput["theme_color"],
  })

  return (
    <FormModal
      title={template ? t("编辑模板") : t("新建模板")}
      className="max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input = read(values)
        if (template) await giftTemplatesApi.update(template.id, input)
        else await giftTemplatesApi.create(input)
        onDone()
      }}
    >
      <InputField
        label={t("名称")}
        name="name"
        maxLength={64}
        defaultValue={template?.name}
        required
      />
      <SelectField
        label={t("类型")}
        value={type}
        onChange={({ target }) => setType(target.value as GiftType)}
      >
        {Object.entries(giftTypes).map(([value, label]) => (
          <option key={value} value={value}>
            {t(label)}
          </option>
        ))}
      </SelectField>
      <TextareaField
        fieldClassName="sm:col-span-2"
        label={t("说明")}
        name="description"
        maxLength={500}
        spellCheck
        defaultValue={template?.description}
      />
      <Group title={type === "mystery" ? t("固定奖励") : t("奖励")}>
        {type === "plan" && (
          <>
            <SelectField
              label={t("套餐", { context: "item" })}
              name="plan_id"
              defaultValue={template?.plan_id ?? ""}
              required
            >
              <option value="" disabled>
                {t("请选择")}
              </option>
              {plans.map(({ id, name }) => (
                <option key={id} value={id}>
                  {name}
                </option>
              ))}
            </SelectField>
            <InputField
              label={t("套餐天数")}
              name="plan_days"
              type="number"
              inputMode="numeric"
              min={1}
              max={3650}
              suffix={t("天")}
              placeholder={t("长期有效")}
              defaultValue={template?.plan_days ?? ""}
            />
          </>
        )}
        <RewardFields
          prefix=""
          reward={template?.reward}
          extends={type !== "plan"}
        />
      </Group>
      {type === "mystery" && (
        <Group title={t("随机获得其中一项")}>
          {pool.map(({ key, item }, index) => (
            <fieldset
              key={key}
              className="grid min-w-0 gap-4 rounded-lg border p-3 sm:col-span-2 sm:grid-cols-2"
            >
              <legend className="px-1 text-sm font-medium">
                {t("奖励 {{number}}", { number: index + 1 })}
              </legend>
              <InputField
                label={t("权重")}
                name={`pool_${key}_weight`}
                type="number"
                inputMode="numeric"
                min={1}
                max={10_000}
                defaultValue={item?.weight ?? 1}
                required
              />
              <RewardFields prefix={`pool_${key}_`} reward={item} extends />
              {pool.length > 1 && (
                <Button
                  variant="outline"
                  className="sm:col-span-2 sm:justify-self-end"
                  onClick={() =>
                    setPool(pool.filter((entry) => entry.key !== key))
                  }
                >
                  {t("移除奖励 {{number}}", { number: index + 1 })}
                </Button>
              )}
            </fieldset>
          ))}
          {pool.length < MAX_POOL && (
            <Button
              variant="outline"
              className="sm:col-span-2 sm:justify-self-start"
              onClick={() =>
                setPool([
                  ...pool,
                  { key: Math.max(...pool.map(({ key }) => key)) + 1 },
                ])
              }
            >
              {t("添加奖励")}
            </Button>
          )}
        </Group>
      )}
      <Group title={t("兑换条件")}>
        <InputField
          label={t("注册不超过")}
          name="new_user_days"
          type="number"
          inputMode="numeric"
          min={1}
          max={3650}
          suffix={t("天")}
          placeholder={t("不限")}
          defaultValue={rules?.new_user_days ?? ""}
        />
        <InputField
          label={t("每人次数")}
          name="max_per_user"
          type="number"
          inputMode="numeric"
          min={1}
          max={1_000_000_000}
          placeholder={t("不限")}
          defaultValue={rules?.max_per_user ?? ""}
        />
        <InputField
          label={t("两次兑换间隔")}
          name="cooldown_hours"
          type="number"
          inputMode="numeric"
          min={1}
          max={8760}
          suffix={t("小时")}
          placeholder={t("不限")}
          defaultValue={rules?.cooldown_hours ?? ""}
        />
        <div className="grid content-start sm:self-end">
          <SwitchField
            label={t("仅限购买过套餐的用户")}
            name="paid_users_only"
            defaultChecked={rules?.paid_users_only}
          />
          <SwitchField
            label={t("仅限受邀注册的用户")}
            name="invited_only"
            defaultChecked={rules?.invited_only}
          />
        </div>
        {type !== "plan" && (
          <>
            <PlansField
              label={t("限定套餐（不选则不限）")}
              name="plan_ids"
              plans={plans}
              defaultValues={rules?.plan_ids}
            />
            <PlansField
              label={t("禁止的套餐")}
              name="excluded_plan_ids"
              plans={plans}
              defaultValues={rules?.excluded_plan_ids}
            />
          </>
        )}
      </Group>
      <Group title={t("额外奖励")}>
        <InputField
          label={t("邀请人获得的余额与流量")}
          name="inviter_percent"
          type="number"
          inputMode="numeric"
          min={0}
          max={100}
          suffix="%"
          defaultValue={rules?.inviter_percent ?? 0}
          required
        />
        <InputField
          label={t("节日奖励比例")}
          name="bonus_percent"
          type="number"
          inputMode="numeric"
          min={101}
          max={1000}
          suffix="%"
          placeholder={t("不使用")}
          defaultValue={rules?.bonus_percent ?? ""}
        />
        <DateTimeField
          label={t("节日开始时间")}
          name="bonus_from"
          defaultIso={rules?.bonus_from}
        />
        <DateTimeField
          label={t("节日结束时间")}
          name="bonus_to"
          defaultIso={rules?.bonus_to}
        />
      </Group>
      <Group title={t("外观")}>
        <InputField
          label={t("图标地址")}
          name="icon_url"
          type="url"
          maxLength={2048}
          placeholder="https://"
          defaultValue={template?.icon_url}
        />
        <InputField
          label={t("背景图网址")}
          name="background_url"
          type="url"
          maxLength={2048}
          placeholder="https://"
          defaultValue={template?.background_url}
        />
        <SelectField
          label={t("主题色")}
          name="theme_color"
          defaultValue={template?.theme_color ?? ""}
        >
          <option value="">{t("跟随站点")}</option>
          <option value="blue">{t("蓝色")}</option>
          <option value="darkblue">{t("深蓝")}</option>
          <option value="black">{t("黑色")}</option>
          <option value="green">{t("绿色")}</option>
        </SelectField>
        <InputField
          label={t("排序（较小的在前）")}
          name="sort"
          type="number"
          inputMode="numeric"
          min={0}
          max={1_000_000}
          defaultValue={template?.sort ?? 0}
          required
        />
      </Group>
      <SwitchField
        label={t("启用")}
        name="enabled"
        defaultChecked={template?.enabled ?? true}
      />
    </FormModal>
  )
}

function Group({ title, children }: { title: string; children: ReactNode }) {
  return (
    <fieldset className="grid min-w-0 gap-4 border-t pt-4 sm:col-span-2 sm:grid-cols-2">
      <legend className="sr-only">{title}</legend>
      <p aria-hidden className="font-medium sm:col-span-2">
        {title}
      </p>
      {children}
    </fieldset>
  )
}

function RewardFields({
  prefix,
  reward,
  extends: extending,
}: {
  prefix: string
  reward?: GiftReward
  // 可以延长有效期和清零已用流量
  extends: boolean
}) {
  return (
    <>
      <MoneyField
        label={t("余额")}
        name={`${prefix}balance`}
        defaultCents={reward?.balance || undefined}
      />
      <InputField
        label={t("流量")}
        name={`${prefix}traffic`}
        type="number"
        inputMode="decimal"
        min={0}
        max={2 ** 20}
        step="any"
        suffix={t("GB")}
        defaultValue={
          reward?.traffic ? Traffic.toGigabytes(reward.traffic) : ""
        }
      />
      <InputField
        label={t("增加设备数")}
        name={`${prefix}devices`}
        type="number"
        inputMode="numeric"
        min={0}
        max={1000}
        suffix={t("台")}
        defaultValue={reward?.devices || ""}
      />
      {extending && (
        <>
          <InputField
            label={t("延长有效期")}
            name={`${prefix}days`}
            type="number"
            inputMode="numeric"
            min={0}
            max={3650}
            suffix={t("天")}
            defaultValue={reward?.days || ""}
          />
          <SwitchField
            label={t("清零已用流量")}
            name={`${prefix}reset_traffic`}
            defaultChecked={reward?.reset_traffic}
          />
        </>
      )}
    </>
  )
}
