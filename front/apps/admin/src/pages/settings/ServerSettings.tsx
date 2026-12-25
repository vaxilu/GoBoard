import { t } from "@goboard/shared/lib/i18n"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"

export function ServerSettings(props: GroupProps<"server">) {
  return (
    <SettingsForm {...props}>
      {(fields) => (
        <Section title={t("通信")}>
          <NumberField
            label={t("节点拉取间隔")}
            {...fields.value("pull_interval")}
            min={10}
            max={3600}
            suffix={t("秒")}
          />
          <NumberField
            label={t("节点上报间隔")}
            {...fields.value("push_interval")}
            min={10}
            max={3600}
            suffix={t("秒")}
          />
        </Section>
      )}
    </SettingsForm>
  )
}
