import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"

import type { Plan } from "../../api/plans"
import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"

export function SiteSettings({
  plans,
  ...props
}: GroupProps<"site"> & { plans: Plan[] }) {
  return (
    <SettingsForm
      {...props}
      readers={{
        trial_plan_id: (values) => values.optionalNumber("trial_plan_id"),
      }}
    >
      {(fields, draft) => (
        <>
          <Section title={t("基本信息")}>
            <InputField
              label={t("站点名称")}
              {...fields.value("name")}
              maxLength={64}
              required
            />
            <InputField
              label={t("站点图标网址")}
              {...fields.value("logo_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
            <InputField
              label={t("站点描述")}
              {...fields.value("description")}
              fieldClassName="sm:col-span-2"
              maxLength={500}
            />
            <InputField
              label={t("用户端网址")}
              {...fields.value("site_url")}
              fieldClassName="sm:col-span-2"
              type="url"
              maxLength={255}
              placeholder="https://www.example.com"
            />
            <TagsField
              fieldClassName="sm:col-span-2"
              label={t("订阅网址")}
              placeholder="https://sub[1-10].example.com"
              {...fields.list("subscribe_urls")}
            />
            <InputField
              label={t("服务条款网址")}
              {...fields.value("tos_url")}
              fieldClassName="sm:col-span-2"
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
            <SwitchField
              label={t("强制使用 HTTPS")}
              {...fields.checked("force_https")}
            />
            <SwitchField
              label={t("工单需等待客服回复后才能再次发送")}
              {...fields.checked("ticket_must_wait_reply")}
            />
          </Section>
          <Section title={t("注册与试用")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("开放注册")}
              {...fields.checked("registration_enabled")}
            />
            <SelectField
              label={t("试用套餐")}
              name="trial_plan_id"
              defaultValue={fields.settings.trial_plan_id ?? ""}
            >
              <option value="">{t("不提供")}</option>
              {plans.map((plan) => (
                <option key={plan.id} value={plan.id}>
                  {plan.name}
                </option>
              ))}
            </SelectField>
            {draft.trial_plan_id && (
              <div className="grid grid-cols-2 content-start items-end gap-4">
                <NumberField
                  label={t("试用小时数")}
                  {...fields.value("trial_hours")}
                  min={0}
                  max={8760}
                  suffix={t("小时")}
                />
                <NumberField
                  label={t("试用分钟数")}
                  {...fields.value("trial_minutes")}
                  min={0}
                  max={59}
                  suffix={t("分钟")}
                />
              </div>
            )}
          </Section>
          <Section title={t("货币")}>
            <InputField
              label={t("货币代码")}
              {...fields.value("currency")}
              pattern="[A-Z]{3,5}"
              title={t("3 到 5 个大写字母")}
              autoCapitalize="characters"
              required
            />
            <InputField
              label={t("货币符号")}
              {...fields.value("currency_symbol")}
              maxLength={8}
            />
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
