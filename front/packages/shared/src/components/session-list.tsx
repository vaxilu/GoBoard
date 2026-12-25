import { useState } from "react"

import { useQuery } from "../hooks/use-query"
import type { AuthApi, Session } from "../lib/auth-api"
import { t } from "../lib/i18n"
import { UserAgent } from "../lib/user-agent"
import { Button } from "./button"
import { Card, CardContent, CardHeader, CardTitle } from "./card"
import { ConfirmDialog } from "./dialog"
import { DateTimeText } from "./page"
import { QueryView } from "./query-view"
import { Badge } from "./status-badge"

// 当前账号在本端的登录设备
export function SessionList({ auth }: { auth: AuthApi }) {
  const sessions = useQuery((signal) => auth.sessions(signal))
  const [revoking, setRevoking] = useState<Session | "others">()
  const close = () => setRevoking(undefined)

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t("登录设备")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <QueryView query={sessions}>
          {(items) => (
            <div className="grid gap-3">
              <ul className="divide-y">
                {items.map((session) => (
                  <SessionItem
                    key={session.id}
                    session={session}
                    onRevoke={() => setRevoking(session)}
                  />
                ))}
              </ul>
              <div className="flex flex-wrap gap-2 empty:hidden max-sm:grid">
                {items.some(({ current }) => !current) && (
                  <Button
                    variant="outline"
                    onClick={() => setRevoking("others")}
                  >
                    {t("退出其他设备")}
                  </Button>
                )}
              </div>
            </div>
          )}
        </QueryView>
      </CardContent>
      {revoking && (
        <ConfirmDialog
          title={
            revoking === "others"
              ? t("退出其他所有设备？")
              : t("退出该设备？")
          }
          description={t("退出后，需要重新登录才能使用。")}
          confirmLabel={t("退出")}
          onClose={close}
          onConfirm={async () => {
            await (revoking === "others"
              ? auth.revokeOtherSessions()
              : auth.revokeSession(revoking.id))
            close()
            sessions.reload()
          }}
        />
      )}
    </Card>
  )
}

function SessionItem({
  session: { user_agent, ip, last_seen_at, current },
  onRevoke,
}: {
  session: Session
  onRevoke: () => void
}) {
  const device = UserAgent.describe(user_agent) || t("未知设备")
  return (
    <li className="flex items-center gap-3 py-3 first:pt-0">
      <div className="grid min-w-0 flex-1 gap-1">
        <p className="flex flex-wrap items-center gap-2 font-medium">
          <bdi className="line-clamp-2 min-w-0 wrap-anywhere">{device}</bdi>
          {current && <Badge tone="good">{t("当前设备")}</Badge>}
        </p>
        <p className="flex flex-wrap gap-x-3 text-muted-foreground">
          <bdi className="wrap-anywhere">{ip}</bdi>
          <span>
            {t("最近活动")} <DateTimeText iso={last_seen_at} />
          </span>
        </p>
      </div>
      {!current && (
        <Button
          size="sm"
          variant="outline"
          aria-label={t("退出 {{name}}", { name: `${device} ${ip}` })}
          onClick={onRevoke}
        >
          {t("退出")}
        </Button>
      )}
    </li>
  )
}
