import {
  InputField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
import { ThemePicker } from "@goboard/shared/components/theme-provider"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import type { SiteSettings } from "../../api/settings"
import { AppearancePreview } from "./AppearancePreview"
import { Section, SettingsForm, type GroupProps } from "./SettingsForm"

export function AppearanceSettings({
  site,
  adminHost,
  hosted,
  ...props
}: GroupProps<"appearance"> & {
  site: SiteSettings
  adminHost: string
  hosted: boolean
}) {
  const [theme, setTheme] = useState<string>(props.settings.theme_color)
  const [background, setBackground] = useState(props.settings.background_url)
  const [html, setHtml] = useState(props.settings.custom_html)
  return (
    <SettingsForm {...props}>
      {(fields) => (
        <>
          <Section title={t("用户端外观")}>
            <fieldset className="min-w-0 sm:col-span-2">
              <legend className="mb-2 text-sm font-medium">{t("主题色")}</legend>
              <ThemePicker value={theme} onChange={setTheme} />
              <input type="hidden" name="theme_color" value={theme} />
            </fieldset>
            <SwitchField
              label={t("允许用户自定义主题色")}
              {...fields.checked("allow_custom_theme")}
            />
            <InputField
              label={t("背景图网址")}
              {...fields.value("background_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
              onChange={(event) => setBackground(event.target.value.trim())}
            />
            <AppearancePreview
              theme={theme}
              background={background}
              site={site}
            />
          </Section>
          <Section title={t("自定义 HTML")}>
            <TextareaField
              fieldClassName="sm:col-span-2"
              label={t("插入用户端页面底部的内容")}
              aria-describedby="custom-html-warning"
              className="font-mono"
              rows={8}
              {...fields.value("custom_html")}
              onChange={(event) => setHtml(event.target.value)}
            />
            <p
              id="custom-html-warning"
              className="text-sm text-muted-foreground sm:col-span-2"
            >
              {t("保存后，其中的脚本会在所有用户的浏览器中执行。")}
              {html.trim() && !adminHost && (
                <span className="mt-1 block text-foreground">
                  {t(
                    "第三方脚本能读取同域名下的后台登录状态，建议在“安全”中设置后台域名。"
                  )}
                </span>
              )}
            </p>
            {hosted && (
              <TagsField
                fieldClassName="sm:col-span-2"
                label={t("允许脚本加载内容的网址")}
                placeholder="https://*.example.com"
                {...fields.list("external_origins")}
              />
            )}
          </Section>
        </>
      )}
    </SettingsForm>
  )
}
