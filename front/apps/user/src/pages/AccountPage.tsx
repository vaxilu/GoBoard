import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { SwitchField } from "@goboard/shared/components/fields"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { PasswordForm } from "@goboard/shared/components/password-form"
import { QueryView } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { UnbindTelegramField } from "@goboard/shared/components/unbind-telegram-field"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState } from "react"

import { accountApi, type Reminders } from "../api/account"
import { auth } from "../api/client"
import { telegramApi } from "../api/telegram"
import { ResetSubscriptionButton } from "../components/reset-subscription"
import { TelegramCard } from "../components/telegram-card"
import { useSiteConfig } from "../site-config"

export function AccountPage() {
  const config = useSiteConfig()
  const profile = useQuery((signal) => accountApi.profile(signal))
  const telegram = useQuery((signal) => telegramApi.get(signal), "", {
    retry: true,
  })

  return (
    <>
      <PageHeader title={t("账号")} />
      <div className="grid items-start gap-4 md:grid-cols-2">
        <div className="grid min-w-0 gap-4">
          <Card>
            <CardHeader>
              <CardTitle>
                <h2>{t("账号信息")}</h2>
              </CardTitle>
            </CardHeader>
            <CardContent>
              <QueryView query={profile}>
                {({ email, created_at, balance, ...reminders }) => (
                  <div className="grid gap-4">
                    <Details
                      items={[
                        [t("邮箱"), <bdi>{email}</bdi>],
                        [t("余额"), Money.format(balance)],
                        [t("注册时间"), <DateTimeText iso={created_at} />],
                      ]}
                    />
                    {config?.remind_enabled && (
                      <ReminderSwitches saved={reminders} />
                    )}
                  </div>
                )}
              </QueryView>
            </CardContent>
          </Card>
          <Card>
            <CardHeader>
              <CardTitle>
                <h2>{t("订阅地址")}</h2>
              </CardTitle>
            </CardHeader>
            <CardContent>
              <ResetSubscriptionButton onReset={telegram.reload} />
            </CardContent>
          </Card>
          <TelegramCard account={telegram} />
        </div>
        <PasswordForm auth={auth} onSaved={telegram.reload}>
          <UnbindTelegramField
            account={telegram}
            name="unbind_telegram"
            defaultChecked
          />
        </PasswordForm>
      </div>
    </>
  )
}

function ReminderSwitches({ saved }: { saved: Reminders }) {
  const [value, setValue] = useState(saved)
  const [pending, setPending] = useState(false)

  async function save(change: Partial<Reminders>) {
    if (pending) return
    const next = {
      remind_expire: value.remind_expire,
      remind_traffic: value.remind_traffic,
      ...change,
    }
    setValue(next)
    setPending(true)
    try {
      await accountApi.setReminders(next)
      Toast.success(t("已保存"))
    } catch (error) {
      setValue(value)
      Toast.error(ApiError.messageOf(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <div className="border-t pt-2">
      <SwitchField
        label={t("套餐到期前发邮件提醒")}
        checked={value.remind_expire}
        onChange={({ target }) => void save({ remind_expire: target.checked })}
      />
      <SwitchField
        label={t("流量快用完时发邮件提醒")}
        checked={value.remind_traffic}
        onChange={({ target }) => void save({ remind_traffic: target.checked })}
      />
    </div>
  )
}
