import type { ComponentProps, FormEvent, ReactNode } from "react"
import { cn } from "cn"

import { useAction } from "../hooks/use-action"
import type { AuthApi } from "../lib/auth-api"
import { FormValues } from "../lib/form-values"
import { t } from "../lib/i18n"
import { Button } from "./button"
import { Card, CardContent, CardHeader, CardTitle } from "./card"
import { FormError, InputField } from "./fields"
import { Preferences } from "./preferences"

export function LoginForm({
  auth,
  children,
  ...page
}: ComponentProps<typeof EntryPage> & { auth: AuthApi }) {
  const { pending, error, run } = useAction()

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const values = new FormValues(event.currentTarget)
    void run(() =>
      auth.login({
        email: values.text("email"),
        password: values.raw("password"),
      })
    )
  }

  return (
    <EntryPage {...page}>
      <form className="grid gap-4" onSubmit={handleSubmit}>
        <InputField
          label={t("邮箱")}
          name="email"
          type="email"
          autoComplete="username"
          required
        />
        <InputField
          label={t("密码")}
          name="password"
          type="password"
          autoComplete="current-password"
          required
        />
        <FormError>{error}</FormError>
        <Button type="submit" disabled={pending}>
          {pending ? t("登录中…") : t("登录")}
        </Button>
      </form>
      {children}
    </EntryPage>
  )
}

// 登录、注册等未登录页面的外框
export function EntryPage({
  title,
  description,
  logo,
  background,
  children,
}: {
  title: string
  description?: string
  logo?: string
  background?: string
  children?: ReactNode
}) {
  return (
    <main
      className="flex min-h-svh flex-col items-center justify-center gap-3 bg-muted/50 bg-cover bg-center p-4"
      style={
        background ? { backgroundImage: `url("${background}")` } : undefined
      }
    >
      <Card className="w-full max-w-sm [--card-spacing:--spacing(6)]">
        <CardHeader>
          {logo && (
            <img src={logo} alt="" className="mb-2 size-12 object-contain" />
          )}
          <CardTitle className="text-lg wrap-anywhere">
            <h1>{title}</h1>
          </CardTitle>
          {description && (
            <p className="wrap-anywhere text-muted-foreground">{description}</p>
          )}
        </CardHeader>
        <CardContent>{children}</CardContent>
      </Card>
      <div className={cn("flex gap-1", background && "rounded-lg bg-card")}>
        <Preferences />
      </div>
    </main>
  )
}
