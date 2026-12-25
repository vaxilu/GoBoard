import { Button } from "@goboard/shared/components/button"
import { LoginForm } from "@goboard/shared/components/login-form"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useLocation, useNavigate } from "react-router"

import { auth } from "../api/client"
import { signInApi } from "../api/sign-in"
import { CustomHtml } from "../components/custom-html"
import { EntryLinks, SiteEntry } from "../components/site-entry"
import { LoginLink } from "../login-link"
import { useSiteConfig } from "../site-config"

export function LoginPage() {
  const config = useSiteConfig()
  const { token } = new LoginLink(useLocation().hash)

  if (token) return <LinkLogin token={token} />

  const links: [string, string][] = []
  if (config?.registration_enabled) links.push(["/register", t("注册账号")])
  if (config?.login_by_mail_link) links.push(["/mail-login", t("邮件登录")])
  if (config?.password_reset_enabled) {
    links.push(["/forgot-password", t("忘记密码")])
  }
  return (
    <LoginForm
      title={config ? t("登录 {{name}}", { name: config.name }) : t("登录")}
      description={config?.description}
      logo={config?.logo_url}
      background={config?.appearance.background_url}
      auth={auth}
    >
      {links.length > 0 && <EntryLinks links={links} />}
      <CustomHtml />
    </LoginForm>
  )
}

// 点击后才使用链接里的令牌：邮件客户端和安全软件会预先打开链接，令牌只能用一次。
// 成功后由 App 跳转，失败时回到登录表单
function LinkLogin({ token }: { token: string }) {
  const config = useSiteConfig()
  const navigate = useNavigate()
  const { pending, run } = useAction()

  function login() {
    void run(async () => {
      try {
        await signInApi.loginWithToken(token)
      } catch (error) {
        Toast.error(ApiError.messageOf(error))
        void navigate("/login", { replace: true })
      }
    })
  }

  return (
    <SiteEntry
      title={config ? t("登录 {{name}}", { name: config.name }) : t("登录")}
    >
      <div className="grid gap-4">
        <p dir="ltr" className="wrap-anywhere text-muted-foreground">
          {window.location.host}
        </p>
        <Button disabled={pending} onClick={login}>
          {pending ? t("登录中…") : t("登录")}
        </Button>
      </div>
    </SiteEntry>
  )
}
