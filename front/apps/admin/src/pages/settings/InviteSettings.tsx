import { MoneyField, SwitchField } from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"

export function InviteSettings(props: GroupProps<"invite">) {
  return (
    <SettingsForm
      {...props}
      readers={{ withdraw_min: (values) => values.cents("withdraw_min") ?? 0 }}
    >
      {(fields, draft) => (
        <>
          <Section title={t("邀请")}>
            <SwitchField
              label={t("注册需要邀请码")}
              {...fields.checked("invite_required")}
            />
            <SwitchField
              label={t("邀请码可重复使用")}
              {...fields.checked("code_reusable")}
            />
            <NumberField
              label={t("每个用户的邀请码数量")}
              {...fields.value("code_limit")}
              min={0}
              max={1000}
              suffix={t("个")}
            />
          </Section>
          <Section title={t("佣金")}>
            <NumberField
              label={t("佣金比例")}
              {...fields.value("commission_rate")}
              min={0}
              max={100}
              suffix="%"
            />
            <SwitchField
              fieldClassName="self-end"
              label={t("只对首个订单返佣")}
              {...fields.checked("commission_first_order_only")}
            />
            <SwitchField
              label={t("自动确认佣金")}
              {...fields.checked("commission_auto_confirm")}
            />
          </Section>
          <Section title={t("提现")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("允许提现")}
              {...fields.checked("withdraw_enabled")}
            />
            {draft.withdraw_enabled && (
              <>
                <MoneyField
                  label={t("最低提现金额")}
                  name="withdraw_min"
                  defaultCents={fields.settings.withdraw_min}
                  required
                />
                <TagsField
                  label={t("提现方式")}
                  {...fields.list("withdraw_methods")}
                />
              </>
            )}
          </Section>
          <Section title={t("三级分销")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("开启三级分销")}
              {...fields.checked("distribution_enabled")}
            />
            {draft.distribution_enabled && (
              <>
                <NumberField
                  label={t("一级比例")}
                  {...fields.value("distribution_rate_l1")}
                  min={0}
                  max={100}
                  suffix="%"
                />
                <NumberField
                  label={t("二级比例")}
                  {...fields.value("distribution_rate_l2")}
                  min={0}
                  max={100}
                  suffix="%"
                />
                <NumberField
                  label={t("三级比例")}
                  {...fields.value("distribution_rate_l3")}
                  min={0}
                  max={100}
                  suffix="%"
                />
              </>
            )}
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
