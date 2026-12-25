import {
  InputField,
  MaskedSecretField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { Section, SettingsForm, type GroupProps } from "./SettingsForm"
import { TelegramConnection } from "./TelegramConnection"

export function TelegramSettings(props: GroupProps<"telegram">) {
  // 保存后仍保持，直到离开页面
  const [replaced, setReplaced] = useState(false)

  return (
    <SettingsForm {...props}>
      {(fields, draft, isDirty) => (
        <>
          <Section title={t("机器人")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("开启机器人")}
              {...fields.checked("bot_enabled")}
            />
            {draft.bot_enabled && (
              <>
                <MaskedSecretField
                  label={t("机器人令牌")}
                  {...fields.value("bot_token")}
                  required
                  onChange={({ target }) => {
                    const old = props.settings.bot_token
                    if (old && target.value !== old) setReplaced(true)
                  }}
                />
                <InputField
                  label={t("Webhook 网址")}
                  {...fields.value("webhook_url")}
                  type="url"
                  maxLength={255}
                  placeholder={t("默认使用用户端网址")}
                />
                {replaced && (
                  <p role="status" className="text-sm sm:col-span-2">
                    {t(
                      "更换机器人后，已绑定的用户需要打开新的机器人并点击“开始”，才能收到消息。"
                    )}
                  </p>
                )}
                {props.settings.bot_enabled && (
                  <TelegramConnection isDirty={isDirty} />
                )}
              </>
            )}
          </Section>
          {draft.bot_enabled && (
            <>
              <Section title={t("通知管理员")}>
                <SwitchField
                  label={t("新工单与用户回复")}
                  {...fields.checked("ticket_notify_enabled")}
                />
                <SwitchField
                  label={t("收款")}
                  {...fields.checked("payment_notify_enabled")}
                />
                <SwitchField
                  label={t("节点离线与恢复")}
                  {...fields.checked("server_notify_enabled")}
                />
              </Section>
              <Section title={t("机器人的回复")}>
                <TextareaField
                  label={t("欢迎语")}
                  {...fields.value("welcome_text")}
                  rows={5}
                  maxLength={1000}
                  placeholder={t("留空时使用默认内容")}
                />
                <TextareaField
                  label={t("帮助文本")}
                  {...fields.value("help_text")}
                  rows={5}
                  maxLength={1000}
                  placeholder={t("留空时使用默认内容")}
                />
              </Section>
              <Section title={t("入群审批")}>
                <TagsField
                  label={t("只允许订阅有效的用户加入的群组 ID")}
                  {...fields.list("group_ids")}
                  fieldClassName="sm:col-span-2"
                  maxLength={17}
                  placeholder="-1001234567890"
                />
                <p className="text-sm text-muted-foreground sm:col-span-2">
                  {t(
                    "把机器人加入群组并设为管理员，再在群里发送 /start@机器人用户名，即可看到群组 ID。"
                  )}
                </p>
              </Section>
            </>
          )}
          <Section title={t("讨论群")}>
            <InputField
              label={t("讨论群链接")}
              {...fields.value("discuss_link")}
              fieldClassName="sm:col-span-2"
              type="url"
              maxLength={2048}
              placeholder="https://t.me/"
            />
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
