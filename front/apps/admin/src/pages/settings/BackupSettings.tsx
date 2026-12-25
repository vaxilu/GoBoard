import {
  InputField,
  MaskedSecretField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"
import { useEffect, useState } from "react"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"
import type { ServerClock } from "./server-clock"

export function BackupSettings({
  available,
  clock,
  ...props
}: GroupProps<"backup"> & { available: boolean; clock: ServerClock }) {
  return (
    <SettingsForm {...props}>
      {(fields, draft) => (
        <>
          <Section title={t("自动备份")}>
            <SwitchField
              label={t("每天自动备份")}
              {...fields.checked("enabled")}
              // 已经开启时仍然可以关闭
              disabled={!available && !fields.settings.enabled}
            />
            {!available && (
              <p className="text-sm text-destructive sm:col-span-2">
                {t(
                  "没有设置备份目录，请在服务器上设置环境变量 GOBOARD_BACKUP_DIR"
                )}
              </p>
            )}
            <div className="grid min-w-0 content-start gap-2">
              <InputField
                label={t("备份时间（服务器时区）")}
                type="time"
                required
                aria-describedby="server-time"
                {...fields.value("time")}
              />
              <ServerTime clock={clock} />
            </div>
            <NumberField
              label={t("保留份数")}
              {...fields.value("keep")}
              min={1}
              max={100}
            />
          </Section>
          <Section title={t("上传到 S3 兼容存储")}>
            <SwitchField
              label={t("备份后上传")}
              {...fields.checked("upload_enabled")}
            />
            {draft.upload_enabled && (
              <>
                <InputField
                  label={t("存储服务地址")}
                  {...fields.value("endpoint")}
                  type="url"
                  required
                  placeholder="https://storage.googleapis.com"
                />
                <InputField
                  label={t("存储桶")}
                  {...fields.value("bucket")}
                  required
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("区域（可选）")}
                  {...fields.value("region")}
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("目录（可选）")}
                  {...fields.value("prefix")}
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <InputField
                  label={t("访问密钥 ID")}
                  {...fields.value("access_key")}
                  required
                  autoComplete="off"
                  autoCapitalize="none"
                  spellCheck={false}
                />
                <MaskedSecretField
                  label={t("访问密钥")}
                  {...fields.value("secret_key")}
                />
              </>
            )}
          </Section>
        </>
      )}
    </SettingsForm>
  )
}

function ServerTime({ clock }: { clock: ServerClock }) {
  const [time, setTime] = useState(() => clock.now())
  useEffect(() => {
    const timer = setInterval(() => setTime(clock.now()), 1000)
    return () => clearInterval(timer)
  }, [clock])
  return (
    <p id="server-time" className="text-sm text-muted-foreground">
      {t("服务器当前时间 {{time}}（{{zone}}）", { time, zone: clock.zone })}
    </p>
  )
}
