import { InputField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

// 字段名为 password 与 confirmation，提交时用 Password.problem 检查
export function NewPasswordFields({ label }: { label: string }) {
  return (
    <>
      <InputField
        label={label}
        name="password"
        type="password"
        autoComplete="new-password"
        required
      />
      <InputField
        label={t("确认密码")}
        name="confirmation"
        type="password"
        autoComplete="new-password"
        required
      />
    </>
  )
}
