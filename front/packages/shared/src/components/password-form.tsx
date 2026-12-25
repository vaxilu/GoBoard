import { useRef, useState, type FormEvent, type ReactNode } from "react"

import { useAction } from "../hooks/use-action"
import { useFormLock } from "../hooks/use-form-lock"
import type { AuthApi } from "../lib/auth-api"
import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Password } from "../lib/password"
import { Button } from "./button"
import { Card, CardContent, CardHeader, CardTitle } from "./card"
import { FormError, InputField } from "./fields"

export function PasswordForm({
  auth,
  children,
  onSaved,
}: {
  auth: AuthApi
  // 随密码一起提交的选项。名为 unbind_telegram 的复选框没有显示时，按解除绑定提交
  children?: ReactNode
  onSaved: () => void
}) {
  const { pending, error, setError, run } = useAction()
  const [saved, setSaved] = useState(false)
  const form = useRef<HTMLFormElement>(null)
  useFormLock(form, pending)

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const next = values.raw("new_password")
    const unbind = event.currentTarget.elements.namedItem("unbind_telegram")
    setSaved(false)
    const problem = Password.problem(next, values.raw("confirmation"))
    if (problem) {
      setError(problem)
      return
    }
    void run(async () => {
      await auth.changePassword(
        values.raw("current_password"),
        next,
        !(unbind instanceof HTMLInputElement) || unbind.checked
      )
      form.current!.reset()
      setSaved(true)
      onSaved()
    })
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t("修改密码")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <form ref={form} className="grid gap-4" onSubmit={handleSubmit}>
          <InputField
            label={t("当前密码")}
            name="current_password"
            type="password"
            autoComplete="current-password"
            required
          />
          <InputField
            label={t("新密码")}
            name="new_password"
            type="password"
            autoComplete="new-password"
            required
          />
          <InputField
            label={t("确认新密码")}
            name="confirmation"
            type="password"
            autoComplete="new-password"
            required
          />
          {children}
          <FormError>{error}</FormError>
          {saved && (
            <p role="status" className="text-sm">
              {t("密码已修改")}
            </p>
          )}
          <Button type="submit" focusableWhenDisabled disabled={pending}>
            {pending ? t("提交中…") : t("修改密码")}
          </Button>
        </form>
      </CardContent>
    </Card>
  )
}
