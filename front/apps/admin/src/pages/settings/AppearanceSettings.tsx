import {
  InputField,
  SelectField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { TagsField } from "@goboard/shared/components/tags-field"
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
  const [background, setBackground] = useState(props.settings.background_url)
  const [html, setHtml] = useState(props.settings.custom_html)
  return (
    <SettingsForm {...props}>
      {(fields, draft) => (
        <>
          <Section title={t("用户端外观")}>
            <SelectField label={t("主题色")} {...fields.value("theme_color")}>
              <option value="default">{t("默认")}</option>
              <option value="blue">{t("蓝色")}</option>
              <option value="darkblue">{t("深蓝")}</option>
              <option value="black">{t("黑色")}</option>
              <option value="green">{t("绿色")}</option>
            </SelectField>
            <InputField
              label={t("背景图网址")}
              {...fields.value("background_url")}
              type="url"
              maxLength={2048}
              placeholder="https://"
              onChange={(event) => setBackground(event.target.value.trim())}
            />
            <AppearancePreview
              theme={draft.theme_color}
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
