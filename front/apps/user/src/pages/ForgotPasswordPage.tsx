import { Button } from "@goboard/shared/components/button"
import { FormError } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Password } from "@goboard/shared/lib/password"
import type { FormEvent } from "react"
import { Navigate, useNavigate } from "react-router"

import { signInApi } from "../api/sign-in"
import { CaptchaField, useCaptcha } from "../components/captcha"
import { EmailCodeField, EmailField } from "../components/email-fields"
import { NewPasswordFields } from "../components/new-password-fields"
import { EntryLinks, SiteEntry } from "../components/site-entry"
import { useSiteConfig } from "../site-config"

export function ForgotPasswordPage() {
  const config = useSiteConfig()
  const captcha = useCaptcha(config?.captcha)
  const navigate = useNavigate()
  const { pending, error, setError, run } = useAction()

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const password = values.raw("password")
    const problem = Password.problem(password, values.raw("confirmation"))
    if (problem) {
      setError(problem)
      return
    }
    void run(async () => {
      await signInApi.resetPassword(
        values.text("email"),
        values.text("email_code"),
        password
      )
      Toast.success(t("密码已重置，请重新登录"))
      void navigate("/login", { replace: true })
    })
  }

  if (config && !config.password_reset_enabled) {
    return <Navigate to="/login" replace />
  }

  return (
    <SiteEntry title={t("重置密码")}>
      <form className="grid gap-4" onSubmit={handleSubmit}>
        <EmailField />
        <CaptchaField captcha={captcha} />
        <EmailCodeField purpose="reset_password" captcha={captcha} />
        <NewPasswordFields label={t("新密码")} />
        <FormError>{error}</FormError>
        <Button type="submit" disabled={pending}>
          {pending ? t("提交中…") : t("重置密码")}
        </Button>
      </form>
      <EntryLinks links={[["/login", t("返回登录")]]} />
    </SiteEntry>
  )
}
