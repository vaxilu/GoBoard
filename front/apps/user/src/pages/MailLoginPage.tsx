import { Button } from "@goboard/shared/components/button"
import { FormError } from "@goboard/shared/components/fields"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { useState, type FormEvent } from "react"
import { Navigate } from "react-router"

import { signInApi } from "../api/sign-in"
import { CaptchaField, useCaptcha } from "../components/captcha"
import { EmailField } from "../components/email-fields"
import { EntryLinks, SiteEntry } from "../components/site-entry"
import { useSiteConfig } from "../site-config"

export function MailLoginPage() {
  const config = useSiteConfig()
  const captcha = useCaptcha(config?.captcha)
  const { pending, error, run } = useAction()
  const [sentTo, setSentTo] = useState<string>()

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const email = new FormValues(event.currentTarget).text("email")
    void run(async () => {
      await signInApi.sendLoginLink(email, await captcha.token())
      setSentTo(email)
    })
  }

  if (config && !config.login_by_mail_link) {
    return <Navigate to="/login" replace />
  }

  return (
    <SiteEntry title={t("邮件登录")}>
      {sentTo ? (
        <p role="status" className="wrap-anywhere">
          {t("如果 {{email}} 已注册，你会收到一封登录邮件。", {
            email: sentTo,
          })}
        </p>
      ) : (
        <form className="grid gap-4" onSubmit={handleSubmit}>
          <EmailField />
          <CaptchaField captcha={captcha} />
          <FormError>{error}</FormError>
          <Button type="submit" disabled={pending}>
            {pending ? t("发送中…") : t("发送登录邮件")}
          </Button>
        </form>
      )}
      <EntryLinks links={[["/login", t("返回登录")]]} />
    </SiteEntry>
  )
}
