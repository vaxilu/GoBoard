import { PageHeader } from "@goboard/shared/components/page"
import { PasswordForm } from "@goboard/shared/components/password-form"
import { SessionList } from "@goboard/shared/components/session-list"
import { UnbindTelegramField } from "@goboard/shared/components/unbind-telegram-field"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { accountApi } from "../api/account"
import { auth } from "../api/client"

export function AccountPage() {
  const profile = useQuery((signal) => accountApi.profile(signal), "", {
    retry: true,
  })
  // 修改密码会退出其他设备，需要重新读取列表
  const [passwordVersion, setPasswordVersion] = useState(0)

  return (
    <>
      <PageHeader title={t("账号安全")} />
      <div className="grid max-w-5xl items-start gap-4 md:grid-cols-2">
        <PasswordForm
          auth={auth}
          onSaved={() => {
            setPasswordVersion(passwordVersion + 1)
            profile.reload()
          }}
        >
          <UnbindTelegramField
            account={profile}
            name="unbind_telegram"
            defaultChecked
          />
        </PasswordForm>
        <SessionList key={passwordVersion} auth={auth} />
      </div>
    </>
  )
}
