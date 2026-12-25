import { InputField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

export function AppSettings(props: GroupProps<"app">) {
  return (
    <SettingsForm {...props}>
      {(fields) => (
        <>
          <Section title="Windows">
            <InputField
              label={t("版本")}
              {...fields.value("windows_version")}
              maxLength={32}
            />
            <InputField
              label={t("下载地址")}
              {...fields.value("windows_download_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
          </Section>
          <Section title="macOS">
            <InputField
              label={t("版本")}
              {...fields.value("macos_version")}
              maxLength={32}
            />
            <InputField
              label={t("下载地址")}
              {...fields.value("macos_download_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
          </Section>
          <Section title="Android">
            <InputField
              label={t("版本")}
              {...fields.value("android_version")}
              maxLength={32}
            />
            <InputField
              label={t("下载地址")}
              {...fields.value("android_download_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
            />
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
