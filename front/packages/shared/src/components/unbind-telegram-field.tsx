import type { ComponentProps } from "react"

import type { Query } from "../hooks/use-query"
import { t } from "../lib/i18n"
import { CheckboxField } from "./fields"

// 重置订阅和修改密码时的选项，没有绑定时不显示，读取绑定状态失败时仍可选择
export function UnbindTelegramField({
  account,
  ...props
}: { account: Query<{ telegram_id: number | null }> } & Omit<
  ComponentProps<typeof CheckboxField>,
  "label"
>) {
  const id = account.data?.telegram_id
  if (id == null && !account.error) return null
  return (
    <CheckboxField
      label={
        id == null
          ? t("同时解除绑定 Telegram 账号")
          : t("同时解除绑定 Telegram 账号（ID：{{id}}）", { id: String(id) })
      }
      {...props}
    />
  )
}
