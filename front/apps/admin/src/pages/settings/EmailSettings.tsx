import { Button } from "@goboard/shared/components/button"
import {
  InputField,
  MaskedSecretField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { TestMailModal } from "../TestMailModal"
import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"
import type { ServerClock } from "./server-clock"

export function EmailSettings({
  clock,
  ...props
}: GroupProps<"email"> & { clock: ServerClock }) {
  const [testing, setTesting] = useState(false)

  return (
    <>
      <SettingsForm {...props}>
        {(fields, _, isDirty) => (
          <>
            <Section title={t("发件服务器")}>
              <InputField
                label={t("服务器地址")}
                {...fields.value("host")}
                placeholder="smtp.example.com"
                autoCapitalize="none"
                spellCheck={false}
              />
              <NumberField
                label={t("端口")}
                {...fields.value("port")}
                min={1}
                max={65535}
              />
              <SelectField label={t("加密方式")} {...fields.value("encryption")}>
                <option value="tls">SSL/TLS</option>
                <option value="starttls">STARTTLS</option>
                <option value="none">{t("不加密")}</option>
              </SelectField>
              <InputField
                label={t("发件地址")}
                {...fields.value("from_address")}
                type="email"
                placeholder="noreply@example.com"
              />
              <InputField
                label={t("用户名")}
                {...fields.value("username")}
                maxLength={254}
                autoComplete="off"
                autoCapitalize="none"
                spellCheck={false}
              />
              <MaskedSecretField
                label={t("密码")}
                {...fields.value("password")}
              />
              <Button
                variant="outline"
                className="justify-self-start max-sm:w-full"
                // 测试使用已保存的设置
                onClick={() =>
                  isDirty()
                    ? Toast.error(t("请先保存修改"))
                    : setTesting(true)
                }
              >
                {t("发送测试邮件")}
              </Button>
            </Section>
            <Section title={t("通知")}>
              <div className="grid min-w-0 content-start gap-2 sm:col-span-2">
                <SwitchField
                  label={t("发送到期与流量提醒")}
                  aria-describedby="remind-time"
                  {...fields.checked("remind_enabled")}
                />
                <p id="remind-time" className="text-sm text-muted-foreground">
                  {t("发送时段 09:00–21:00（服务器时区 {{zone}}）", {
                    zone: clock.zone,
                  })}
                </p>
              </div>
            </Section>
          </>
        )}
      </SettingsForm>
      {testing && (
        <TestMailModal template="notify" onClose={() => setTesting(false)} />
      )}
    </>
  )
}
