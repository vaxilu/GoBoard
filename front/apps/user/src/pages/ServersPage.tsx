import { buttonVariants } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { Details, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import {
  Badge,
  Tags,
  type SubscriptionStatus,
} from "@goboard/shared/components/status-badge"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { protocolNames } from "@goboard/shared/lib/protocol"
import { Rate } from "@goboard/shared/lib/units"
import { Link } from "react-router"

import { serversApi, type UserServer } from "../api/servers"
import { subscriptionApi } from "../api/subscription"

export function ServersPage() {
  const query = useQuery((signal) => serversApi.list(signal))

  return (
    <>
      <PageHeader title={t("节点")} />
      <QueryView query={query}>
        {({ servers, utc_offset }) =>
          servers.length === 0 ? (
            <NoServers />
          ) : (
            <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
              {servers.map((server) => (
                <li key={server.id} className="min-w-0">
                  <Card className="h-full">
                    <CardContent className="grid gap-2">
                      <div className="flex items-start justify-between gap-3">
                        <bdi className="min-w-0 text-base font-medium wrap-anywhere">
                          {server.name}
                        </bdi>
                        <Badge tone={server.online ? "primary" : "warning"}>
                          {server.online ? t("在线") : t("离线")}
                        </Badge>
                      </div>
                      <p className="text-muted-foreground">
                        {protocolNames[server.protocol]} ·{" "}
                        {Rate.format(server.rate_percent)}
                      </p>
                      <Tags tags={server.tags} />
                      {server.rate_ranges.length > 0 && (
                        <RatePeriods server={server} utcOffset={utc_offset} />
                      )}
                    </CardContent>
                  </Card>
                </li>
              ))}
            </ul>
          )
        }
      </QueryView>
    </>
  )
}

const needsPlan: Record<SubscriptionStatus, boolean> = {
  none: true,
  expired: true,
  active: false,
  exhausted: false,
}

function NoServers() {
  const { data } = useQuery((signal) => subscriptionApi.get(signal))
  return (
    <EmptyState
      action={
        data &&
        needsPlan[data.status] && (
          <Link to="/plans" className={buttonVariants()}>
            {t("选购套餐")}
          </Link>
        )
      }
    >
      {t("暂无可用节点")}
    </EmptyState>
  )
}

// 时段按浏览器所在时区显示
function RatePeriods({
  server,
  utcOffset,
}: {
  server: UserServer
  utcOffset: number
}) {
  const time = (value: string) => DateTime.localClock(value, utcOffset)
  return (
    <div className="border-t pt-2">
      <Details
        items={[
          ...server.rate_ranges.map(
            ({ start, end, rate_percent }): [string, string] => [
              I18n.isolate(`${time(start)} – ${time(end)}`),
              Rate.format(rate_percent),
            ]
          ),
          [t("其余时间"), Rate.format(server.base_rate_percent)],
        ]}
      />
    </div>
  )
}
