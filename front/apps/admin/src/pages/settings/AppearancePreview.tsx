import { Brand } from "@goboard/shared/components/brand"
import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { SwitchField } from "@goboard/shared/components/fields"
import { themeStyle } from "@goboard/shared/components/theme-provider"
import { t } from "@goboard/shared/lib/i18n"

import type { SiteSettings } from "../../api/settings"

// 用尚未保存的主题色和背景图显示用户端登录页的示意，深浅色与管理端相同
export function AppearancePreview({
  theme,
  background,
  site,
}: {
  theme: string
  background: string
  site: SiteSettings
}) {
  return (
    <div
      role="img"
      aria-label={t("外观预览")}
      data-theme={theme}
      className="rounded-lg border bg-background bg-cover bg-center p-6 text-foreground sm:col-span-2"
      style={{
        ...themeStyle(theme),
        // 与后端的校验一致，这些字符会截断 CSS
        backgroundImage: /^https:\/\/[^\s"'()\\]+$/.test(background)
          ? `url("${background}")`
          : undefined,
      }}
    >
      <Card inert className="mx-auto max-w-xs">
        <CardContent className="grid gap-3">
          <Brand name={site.name} logo={site.logo_url} />
          {site.description && (
            <p className="text-sm wrap-anywhere text-muted-foreground">
              {site.description}
            </p>
          )}
          <SwitchField label={t("示例开关")} defaultChecked />
          <Button>{t("示例按钮")}</Button>
        </CardContent>
      </Card>
    </div>
  )
}
