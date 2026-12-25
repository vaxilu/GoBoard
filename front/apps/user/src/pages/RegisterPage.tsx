import { Button } from "@goboard/shared/components/button"
import {
  CheckboxField,
  FormError,
  InputField,
} from "@goboard/shared/components/fields"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { Password } from "@goboard/shared/lib/password"
import { useEffect, type FormEvent } from "react"
import { Navigate, useSearchParams } from "react-router"

import { signInApi } from "../api/sign-in"
import { CaptchaField, useCaptcha } from "../components/captcha"
import { EmailCodeField, EmailField } from "../components/email-fields"
import { NewPasswordFields } from "../components/new-password-fields"
import { EntryLinks, SiteEntry } from "../components/site-entry"
import { useSiteConfig } from "../site-config"

export function RegisterPage() {
  const config = useSiteConfig()
  // 邀请链接形如 /register?code=…
  const inviteCode = useSearchParams()[0].get("code") ?? ""
  const captcha = useCaptcha(config?.captcha)
  const { pending, error, setError, run } = useAction()

  useEffect(() => {
    // 只用于统计，失败时不影响注册
    if (inviteCode) signInApi.visitInvite(inviteCode).catch(() => undefined)
  }, [inviteCode])

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    const password = values.raw("password")
    const problem = Password.problem(password, values.raw("confirmation"))
    if (problem) {
      setError(problem)
      return
    }
    void run(async () =>
      signInApi.register({
        email: values.text("email"),
        password,
        email_code: values.text("email_code"),
        invite_code: values.text("invite_code"),
        captcha_token: await captcha.token(),
      })
    )
  }

  if (config && !config.registration_enabled) {
    return <Navigate to="/login" replace />
  }

  return (
    <SiteEntry
      title={config ? t("注册 {{name}}", { name: config.name }) : t("注册")}
    >
      <form className="grid gap-4" onSubmit={handleSubmit}>
        <EmailField suffixes={config?.email_suffixes} />
        {config?.email_verification_enabled && (
          <EmailCodeField purpose="register" captcha={captcha} />
        )}
        <NewPasswordFields label={t("密码")} />
        <InputField
          label={config?.invite_required ? t("邀请码") : t("邀请码（选填）")}
          name="invite_code"
          defaultValue={inviteCode}
          readOnly={inviteCode !== ""}
          required={config?.invite_required}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={64}
        />
        {config?.tos_url && (
          <div className="flex flex-wrap items-center gap-x-4">
            <CheckboxField label={t("我已阅读并同意服务条款")} required />
            <a
              href={config.tos_url}
              target="_blank"
              rel="noreferrer"
              className="flex h-11 items-center text-sm underline underline-offset-4"
            >
              {t("查看服务条款")}
            </a>
          </div>
        )}
        <CaptchaField captcha={captcha} />
        <FormError>{error}</FormError>
        <Button type="submit" disabled={pending}>
          {pending ? t("注册中…") : t("注册")}
        </Button>
      </form>
      <EntryLinks links={[["/login", t("返回登录")]]} />
    </SiteEntry>
  )
}
