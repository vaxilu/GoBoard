import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import { resetMethods } from "../../reset-methods"
import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

export function SubscribeSettings(props: GroupProps<"subscribe">) {
  return (
    <SettingsForm
      {...props}
      confirm={({ path }) =>
        path === props.settings.path
          ? undefined
          : t(
              "修改订阅路径后，用户现有的订阅地址立即失效，需要重新导入订阅。"
            )
      }
    >
      {(fields, draft) => (
        <>
          <Section title={t("订阅")}>
            <InputField
              label={t("订阅路径")}
              {...fields.value("path")}
              pattern="[A-Za-z0-9_\-]{1,64}"
              title={t("字母、数字、下划线或连字符")}
              autoCapitalize="none"
              spellCheck={false}
              required
            />
            <SelectField
              label={t("默认流量重置方式")}
              {...fields.value("default_reset_method")}
            >
              {Object.entries(resetMethods)
                .filter(([value]) => value !== "system")
                .map(([value, label]) => (
                  <option key={value} value={value}>
                    {t(label)}
                  </option>
                ))}
            </SelectField>
            <SwitchField
              label={t("在节点列表中显示流量与到期时间")}
              {...fields.checked("show_info_nodes")}
            />
            <SwitchField
              label={t("在节点名称中显示协议")}
              {...fields.checked("show_protocol_in_name")}
            />
            <SwitchField
              label={t("在节点名称中显示标签")}
              {...fields.checked("show_tags_in_name")}
            />
          </Section>
          <Section title={t("更换套餐与续费")}>
            <SwitchField
              label={t("允许用户更换套餐")}
              {...fields.checked("plan_change_enabled")}
            />
            {draft.plan_change_enabled && (
              <SwitchField
                label={t("更换时折抵原套餐")}
                {...fields.checked("surplus_enabled")}
              />
            )}
            <SwitchField
              label={t("续费时重置流量")}
              {...fields.checked("reset_on_renewal")}
            />
            {draft.plan_change_enabled && (
              <SwitchField
                label={t("更换套餐时重置流量")}
                {...fields.checked("reset_on_plan_change")}
              />
            )}
          </Section>
          <Section title={t("新用户默认提醒")}>
            <SwitchField
              label={t("到期提醒")}
              {...fields.checked("default_remind_expire")}
            />
            <SwitchField
              label={t("流量提醒")}
              {...fields.checked("default_remind_traffic")}
            />
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
