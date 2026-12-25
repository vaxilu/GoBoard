import {
  InputField,
  MaskedSecretField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { t } from "@goboard/shared/lib/i18n"

import {
  NumberField,
  Section,
  SettingsForm,
  type GroupProps,
} from "./SettingsForm"

export function SafeSettings({
  hosted,
  ...props
}: GroupProps<"safe"> & { hosted: boolean }) {
  return (
    <SettingsForm {...props}>
      {(fields, draft) => (
        <>
          <Section title={t("邮箱")}>
            <SwitchField
              label={t("注册时验证邮箱")}
              {...fields.checked("email_verification_enabled")}
            />
            <SwitchField
              label={t("允许用邮件链接登录")}
              {...fields.checked("login_by_mail_link")}
            />
            <SwitchField
              label={t("禁止用邮箱别名注册")}
              {...fields.checked("email_alias_blocked")}
            />
            <SwitchField
              label={t("限制注册邮箱的后缀")}
              {...fields.checked("email_suffix_whitelist_enabled")}
            />
            {draft.email_suffix_whitelist_enabled && (
              <TagsField
                fieldClassName="sm:col-span-2"
                label={t("允许的邮箱后缀")}
                placeholder="example.com"
                {...fields.list("email_suffix_whitelist")}
              />
            )}
          </Section>
          <Section title={t("人机验证")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("开启人机验证")}
              {...fields.checked("captcha_enabled")}
            />
            {draft.captcha_enabled && (
              <>
                <SelectField
                  fieldClassName="sm:col-span-2"
                  label={t("验证方式")}
                  {...fields.value("captcha_type")}
                >
                  <option value="recaptcha">reCAPTCHA v2</option>
                  <option value="recaptcha_v3">reCAPTCHA v3</option>
                  <option value="turnstile">Cloudflare Turnstile</option>
                </SelectField>
                {draft.captcha_type === "recaptcha" && (
                  <>
                    <InputField
                      label={t("站点密钥")}
                      {...fields.value("recaptcha_site_key")}
                      maxLength={256}
                      required
                    />
                    <MaskedSecretField
                      label={t("服务端密钥")}
                      {...fields.value("recaptcha_secret_key")}
                      required
                    />
                  </>
                )}
                {draft.captcha_type === "recaptcha_v3" && (
                  <>
                    <InputField
                      label={t("站点密钥")}
                      {...fields.value("recaptcha_v3_site_key")}
                      maxLength={256}
                      required
                    />
                    <MaskedSecretField
                      label={t("服务端密钥")}
                      {...fields.value("recaptcha_v3_secret_key")}
                      required
                    />
                    <NumberField
                      label={t("最低分数")}
                      {...fields.value("recaptcha_v3_min_score")}
                      inputMode="decimal"
                      min={0}
                      max={1}
                      step={0.1}
                    />
                  </>
                )}
                {draft.captcha_type === "turnstile" && (
                  <>
                    <InputField
                      label={t("站点密钥")}
                      {...fields.value("turnstile_site_key")}
                      maxLength={256}
                      required
                    />
                    <MaskedSecretField
                      label={t("服务端密钥")}
                      {...fields.value("turnstile_secret_key")}
                      required
                    />
                  </>
                )}
              </>
            )}
          </Section>
          <Section title={t("频率限制")}>
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("限制同一 IP 的注册次数")}
              {...fields.checked("register_limit_enabled")}
            />
            {draft.register_limit_enabled && (
              <>
                <NumberField
                  label={t("注册次数")}
                  {...fields.value("register_limit_count")}
                  min={1}
                  max={10000}
                  suffix={t("次")}
                />
                <NumberField
                  label={t("统计时长")}
                  {...fields.value("register_limit_minutes")}
                  min={1}
                  max={10080}
                  suffix={t("分钟")}
                />
              </>
            )}
            <SwitchField
              fieldClassName="sm:col-span-2"
              label={t("限制密码错误次数")}
              {...fields.checked("password_limit_enabled")}
            />
            {draft.password_limit_enabled && (
              <>
                <NumberField
                  label={t("错误次数")}
                  {...fields.value("password_limit_count")}
                  min={1}
                  max={10000}
                  suffix={t("次")}
                />
                <NumberField
                  label={t("限制时长")}
                  {...fields.value("password_limit_minutes")}
                  min={1}
                  max={10080}
                  suffix={t("分钟")}
                />
              </>
            )}
          </Section>
          <Section title={t("访问")}>
            {/* 页面改由其他程序提供后，仍要能关闭已经开启的限制 */}
            {(hosted || fields.settings.site_host_only) && (
              <SwitchField
                fieldClassName="sm:col-span-2"
                label={t("只允许通过用户端网址访问")}
                {...fields.checked("site_host_only")}
              />
            )}
            <InputField
              label={t("后台域名")}
              {...fields.value("admin_host")}
              placeholder="admin.example.com"
              maxLength={253}
              autoCapitalize="none"
              spellCheck={false}
            />
            {hosted && (
              <InputField
                label={t("后台路径")}
                {...fields.value("admin_path")}
                pattern="[A-Za-z0-9_\-]{8,64}"
                title={t("8 到 64 位字母、数字、下划线或连字符")}
                autoCapitalize="none"
                spellCheck={false}
                required
              />
            )}
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
