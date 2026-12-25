import { Button } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { Details } from "@goboard/shared/components/page"
import { Toast } from "@goboard/shared/components/toast"
import type { Query } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { page } from "@goboard/shared/lib/page"
import { Suspense, useState, type ReactNode } from "react"

import { telegramApi, type TelegramAccount } from "../api/telegram"

const TelegramBindModal = page(
  () => import("../pages/TelegramBindModal"),
  "TelegramBindModal"
)

// 站点没有开放机器人时不显示，已绑定的仍可解绑
export function TelegramCard({ account }: { account: Query<TelegramAccount> }) {
  const [open, setOpen] = useState<"bind" | "unbind">()
  const close = () => setOpen(undefined)

  if (!account.data) return null
  const { bot_username, telegram_id } = account.data
  if (!bot_username && telegram_id === null) return null

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>Telegram</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid justify-items-start gap-4">
        {telegram_id === null ? (
          <>
            <p className="text-sm">
              {t("绑定后可以在 Telegram 中查看流量、获取订阅地址。")}
            </p>
            <Button onClick={() => setOpen("bind")}>
              {t("绑定 Telegram")}
            </Button>
          </>
        ) : (
          <>
            <Details
              items={[
                [t("Telegram 账号 ID"), telegram_id],
                ...(bot_username
                  ? [
                      [
                        t("机器人"),
                        <a
                          href={`https://t.me/${bot_username}`}
                          target="_blank"
                          rel="noreferrer"
                          className="inline-flex min-h-11 items-center underline underline-offset-4 compact:min-h-0"
                        >
                          <bdi>@{bot_username}</bdi>
                        </a>,
                      ] as [string, ReactNode],
                    ]
                  : []),
              ]}
            />
            <Button variant="outline" onClick={() => setOpen("unbind")}>
              {t("解除绑定")}
            </Button>
          </>
        )}
      </CardContent>
      {open === "bind" && (
        <Suspense>
          <TelegramBindModal
            onBound={() => {
              close()
              Toast.success(t("已绑定 Telegram"))
              account.reload()
            }}
            onClose={close}
          />
        </Suspense>
      )}
      {open === "unbind" && (
        <ConfirmDialog
          title={t("解除绑定 Telegram？")}
          description={t("解除后，机器人不再显示你的流量和订阅地址。")}
          confirmLabel={t("解除绑定")}
          onConfirm={async () => {
            await telegramApi.unbind()
            close()
            account.reload()
          }}
          onClose={close}
        />
      )}
    </Card>
  )
}
