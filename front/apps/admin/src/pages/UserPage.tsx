import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { DataList } from "@goboard/shared/components/data-list"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatCard } from "@goboard/shared/components/stat-card"
import {
  Badge,
  OnlineBadge,
  StatusBadge,
} from "@goboard/shared/components/status-badge"
import { Tabs } from "@goboard/shared/components/tabs"
import { Toast } from "@goboard/shared/components/toast"
import { TrafficChart } from "@goboard/shared/components/traffic-chart"
import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, msg, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { ReturnPath } from "@goboard/shared/lib/return-path"
import { Limit, Rate, Traffic } from "@goboard/shared/lib/units"
import { UserAgent } from "@goboard/shared/lib/user-agent"
import { ArrowLeft } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Link, useLocation, useNavigate, useParams } from "react-router"

import { plansApi } from "../api/plans"
import {
  usersApi,
  type BalanceAccount,
  type BalanceLog,
  type Commission,
  type CommissionMode,
  type UserDetail,
  type UserSession,
} from "../api/users"
import { useListParams } from "../use-list-params"
import { UserConditions } from "../user-conditions"
import { CopyableCode } from "./CopyableCode"
import { LastOnline } from "./LastOnline"
import { OrderList } from "./OrderList"
import { ResetLogs } from "./ResetLogs"
import { UserDialogs, type UserDialog } from "./UserDialogs"

export function UserPage() {
  const id = Number(useParams().id)
  const navigate = useNavigate()
  const { state } = useLocation()
  // 切换标签页后浏览历史里不再有 state，因此只在打开时读取
  const [list] = useState(() => {
    const from = ReturnPath.of(state)
    return from.startsWith("/users") ? from : "/users"
  })
  const user = useQuery((signal) => usersApi.get(id, signal), String(id))
  const plans = useQuery((signal) => plansApi.list(signal))
  const [dialog, setDialog] = useState<UserDialog>()
  const [unbinding, setUnbinding] = useState(false)
  // 修改后递增，使各标签页重新读取
  const [version, setVersion] = useState(0)
  const { data } = user

  function refresh() {
    user.reload()
    setVersion((value) => value + 1)
  }

  return (
    <>
      <PageHeader title={data?.id === id ? data.email : t("用户详情")}>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            nativeButton={false}
            role={undefined}
            render={<Link to={list} />}
            variant="outline"
          >
            <ArrowLeft className="rtl:-scale-x-100" />
            {t("返回列表")}
          </Button>
          {data && (
            <>
              <Button
                disabled={!plans.data}
                onClick={() => setDialog({ kind: "edit", user: data })}
              >
                {t("编辑")}
              </Button>
              <ActionMenu
                label={t("更多操作")}
                actions={[
                  {
                    label: t("修改密码"),
                    onSelect: () => setDialog({ kind: "password", user: data }),
                  },
                  {
                    label: t("分配订单"),
                    onSelect: () =>
                      setDialog({ kind: "assign-order", user: data }),
                  },
                  {
                    label: t("调整余额"),
                    onSelect: () => setDialog({ kind: "balance", user: data }),
                  },
                  {
                    label: t("重置流量"),
                    onSelect: () =>
                      setDialog({ kind: "reset-traffic", user: data }),
                  },
                  {
                    label: t("重置订阅"),
                    onSelect: () =>
                      setDialog({ kind: "reset-subscription", user: data }),
                  },
                  ...(data.telegram_id === null
                    ? []
                    : [
                        {
                          label: t("解绑 Telegram"),
                          onSelect: () => setUnbinding(true),
                        },
                      ]),
                  {
                    label: t("删除"),
                    destructive: true,
                    onSelect: () => setDialog({ kind: "delete", user: data }),
                  },
                ]}
              />
            </>
          )}
        </div>
      </PageHeader>
      <QueryView query={user}>
        {(user) => (
          <Tabs
            key={user.id}
            label={t("用户详情")}
            tabs={[
              {
                value: "overview",
                label: t("概览"),
                content: () => <Overview user={user} />,
              },
              {
                value: "traffic",
                label: t("流量记录"),
                content: () => <TrafficRecords key={version} id={id} />,
              },
              {
                value: "orders",
                label: t("订单"),
                content: () => (
                  <OrderList key={version} filter={{ user_id: String(id) }} />
                ),
              },
              {
                value: "balance",
                label: t("余额流水"),
                content: () => <BalanceLogs key={version} id={id} />,
              },
              {
                value: "commissions",
                label: t("佣金记录"),
                content: () => <Commissions key={version} id={id} />,
              },
              {
                value: "resets",
                label: t("重置记录"),
                content: () => (
                  <ResetLogs key={version} filter={{ user_id: id }} />
                ),
              },
              {
                value: "sessions",
                label: t("登录设备"),
                content: () => <Sessions key={version} id={id} />,
              },
            ]}
          />
        )}
      </QueryView>
      {dialog && (
        <UserDialogs
          dialog={dialog}
          plans={plans.data ?? []}
          onDone={() => {
            setDialog(undefined)
            if (dialog.kind === "delete") void navigate(list)
            else refresh()
          }}
          onClose={() => setDialog(undefined)}
        />
      )}
      {unbinding && (
        <ConfirmDialog
          title={t("解绑 Telegram？")}
          description={t("解绑后，用户需要重新绑定才能使用机器人。")}
          confirmLabel={t("解绑")}
          onClose={() => setUnbinding(false)}
          onConfirm={async () => {
            await usersApi.unbindTelegram(id)
            setUnbinding(false)
            refresh()
          }}
        />
      )}
    </>
  )
}

const commissionModes: Record<CommissionMode, string> = {
  system: msg("跟随系统设置"),
  every: msg("每笔订单"),
  first: msg("仅首笔订单"),
}

const linkClass =
  "inline-flex min-h-11 items-center underline underline-offset-4 compact:min-h-0"

const dateTime = (iso: string | null, empty = "—") =>
  iso === null ? empty : <DateTimeText iso={iso} />

function Overview({ user }: { user: UserDetail }) {
  const none = "—"

  return (
    <div className="grid gap-4">
      <ul className="grid gap-3 sm:grid-cols-2 md:gap-4 lg:grid-cols-4">
        <StatCard label={t("余额")} value={Money.format(user.balance)} />
        <StatCard
          label={t("佣金余额")}
          value={Money.format(user.commission_balance)}
        />
        <StatCard
          label={t("在线设备")}
          value={I18n.number(user.online_devices)}
          total={Limit.devices(user.device_limit)}
        />
        <StatCard
          label={t("剩余流量")}
          value={Traffic.format(
            Math.max(0, user.traffic_limit - user.upload - user.download)
          )}
        />
      </ul>
      <div className="grid gap-4 lg:grid-cols-2 xl:grid-cols-3">
        <InfoCard
          title={t("订阅")}
          items={[
            [t("状态"), <StatusBadge status={user.status} />],
            [t("套餐", { context: "item" }), user.plan_name ?? none],
            [t("权限组"), user.group_name ?? none],
            [
              t("流量"),
              <TrafficMeter
                className="min-w-40"
                used={user.upload + user.download}
                limit={user.traffic_limit}
              />,
            ],
            [
              t("到期时间"),
              user.plan_id === null
                ? none
                : dateTime(user.expired_at, t("长期有效")),
            ],
            [t("下次重置"), dateTime(user.next_reset_at)],
            [t("上次重置"), dateTime(user.last_reset_at)],
            [t("重置次数"), I18n.number(user.reset_count)],
            [t("限速"), Limit.speed(user.speed_limit)],
          ]}
        >
          {user.subscribe_url && (
            <CopyButton text={user.subscribe_url} label={t("复制订阅地址")} />
          )}
        </InfoCard>
        <InfoCard
          title={t("账号")}
          items={[
            [t("用户 ID"), user.id],
            [t("UUID"), <CopyableCode code={user.uuid} />],
            [
              t("身份"),
              user.is_admin ? (
                <Badge tone="neutral">{t("管理员")}</Badge>
              ) : (
                t("用户", { context: "item" })
              ),
            ],
            [t("在线状态"), <OnlineBadge online={user.online_devices > 0} />],
            [t("注册时间"), dateTime(user.created_at)],
            [t("最近登录"), dateTime(user.last_login_at)],
            [t("最后在线"), <LastOnline user={user} />],
            [t("Telegram 账号"), user.telegram_id ?? none],
            [t("到期提醒"), user.remind_expire ? t("开启") : t("关闭")],
            [t("流量提醒"), user.remind_traffic ? t("开启") : t("关闭")],
            [t("备注"), user.remarks || none],
            [
              t("工单"),
              <Link
                className={linkClass}
                to={`/tickets?status=all&user_id=${user.id}`}
              >
                {t("查看工单")}
              </Link>,
            ],
          ]}
        />
        <InfoCard
          className="lg:max-xl:col-span-2"
          title={t("邀请与优惠")}
          items={[
            [
              t("邀请人"),
              user.inviter_id === null ? (
                none
              ) : (
                <Link className={linkClass} to={`/users/${user.inviter_id}`}>
                  <bdi>{user.inviter_email}</bdi>
                </Link>
              ),
            ],
            [
              t("邀请的用户"),
              user.invitee_count === 0 ? (
                I18n.number(0)
              ) : (
                <Link
                  className={linkClass}
                  to={UserConditions.link("inviter_id", user.id)}
                >
                  {t("查看 {{count}} 个用户", { count: user.invitee_count })}
                </Link>
              ),
            ],
            [
              t("专属折扣（减免）"),
              user.discount === null ? none : I18n.percent(user.discount / 100),
            ],
            [t("返佣方式"), t(commissionModes[user.commission_mode])],
            [
              t("返佣比例"),
              user.commission_rate === null
                ? t("跟随系统设置")
                : I18n.percent(user.commission_rate / 100),
            ],
          ]}
        />
      </div>
    </div>
  )
}

function TrafficRecords({ id }: { id: number }) {
  const { page, setPage } = useListParams()
  const traffic = useQuery((signal) => usersApi.traffic(id, signal))
  return (
    <QueryView query={traffic}>
      {(days) => {
        const rows = days
          .toReversed()
          .flatMap(({ date, rates }) =>
            rates.map((rate) => ({ date, ...rate }))
          )
          .map((row, index) => ({ id: index, ...row }))
        return (
          <div className="grid gap-4">
            <TrafficChart items={days} />
            <div>
              <DataList
                label={t("流量记录")}
                rows={page.slice(rows)}
                rowKey={(row) => row.id}
                empty={t("暂无流量")}
                columns={[
                  {
                    header: t("日期"),
                    cell: (row) => DateTime.formatDay(row.date),
                  },
                  {
                    header: t("倍率"),
                    cell: (row) => Rate.format(row.rate_percent),
                  },
                  {
                    header: t("上传"),
                    cell: (row) => Traffic.format(row.upload),
                  },
                  {
                    header: t("下载"),
                    cell: (row) => Traffic.format(row.download),
                  },
                  {
                    header: t("计入额度"),
                    cell: (row) => Traffic.format(row.charged),
                  },
                ]}
              />
              <Pagination
                page={page}
                total={rows.length}
                onChange={setPage}
              />
            </div>
          </div>
        )
      }}
    </QueryView>
  )
}

function InfoCard({
  className,
  title,
  items,
  children,
}: {
  className?: string
  title: string
  items: [string, ReactNode][]
  children?: ReactNode
}) {
  return (
    <Card className={className}>
      <CardHeader>
        <CardTitle>
          <h2>{title}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">
        <Details items={items} />
        <div className="empty:hidden">{children}</div>
      </CardContent>
    </Card>
  )
}

const accountLabels: Record<BalanceAccount, string> = {
  balance: msg("余额"),
  commission: msg("佣金余额"),
}

const kindLabels: Record<string, string> = {
  admin: msg("管理员调整"),
  order: msg("支付订单"),
  refund: msg("订单退回"),
  payment: msg("收款存入"),
  surplus: msg("套餐折抵"),
  commission: msg("佣金"),
  transfer: msg("佣金转余额"),
  withdraw: msg("提现"),
  gift_card: msg("礼品卡"),
}

function BalanceLogs({ id }: { id: number }) {
  const { page, setPage } = useListParams()
  const logs = useQuery(
    (signal) => usersApi.balanceLogs(id, page, signal),
    `${id} ${page}`
  )
  return (
    <QueryView query={logs}>
      {({ items, total }) => (
        <>
          <DataList<BalanceLog>
            label={t("余额流水")}
            rows={items}
            rowKey={(log) => log.id}
            empty={t("暂无余额流水")}
            columns={[
              {
                header: t("时间"),
                cell: (log) => <DateTimeText iso={log.created_at} />,
              },
              {
                header: t("账户"),
                cell: (log) => t(accountLabels[log.account]),
              },
              {
                header: t("类型"),
                cell: (log) => t(kindLabels[log.kind] ?? log.kind),
              },
              {
                header: t("变动"),
                cell: (log) =>
                  I18n.isolate(
                    `${log.amount > 0 ? "+" : ""}${Money.format(log.amount)}`
                  ),
              },
              {
                header: t("变动后"),
                cell: (log) => Money.format(log.balance_after),
              },
              {
                header: t("关联"),
                long: true,
                cell: (log) => <bdi>{log.ref || "—"}</bdi>,
              },
              {
                header: t("操作人"),
                long: true,
                cell: (log) => <bdi>{log.operator_email || "—"}</bdi>,
              },
              {
                header: t("备注"),
                long: true,
                cell: (log) => <bdi>{log.note || "—"}</bdi>,
              },
            ]}
          />
          <Pagination
            page={page}
            total={total}
            onChange={setPage}
          />
        </>
      )}
    </QueryView>
  )
}

function Commissions({ id }: { id: number }) {
  const { page, setPage } = useListParams()
  const commissions = useQuery(
    (signal) => usersApi.commissions(id, page, signal),
    `${id} ${page}`
  )
  return (
    <QueryView query={commissions}>
      {({ items, total }) => (
        <>
          <DataList<Commission>
            label={t("佣金记录")}
            rows={items}
            rowKey={(item) => item.id}
            empty={t("暂无佣金记录")}
            columns={[
              {
                header: t("时间"),
                cell: (item) => <DateTimeText iso={item.created_at} />,
              },
              {
                header: t("下单用户"),
                long: true,
                cell: (item) => <bdi>{item.buyer_email}</bdi>,
              },
              {
                header: t("订单号"),
                cell: (item) => (
                  <Link className={linkClass} to={`/orders?q=${item.order_no}`}>
                    <span className="font-mono text-xs wrap-anywhere">
                      {item.order_no}
                    </span>
                  </Link>
                ),
              },
              {
                header: t("级别", { context: "commission" }),
                cell: (item) => I18n.number(item.level),
              },
              {
                header: t("佣金"),
                cell: (item) => Money.format(item.amount),
              },
            ]}
          />
          <Pagination
            page={page}
            total={total}
            onChange={setPage}
          />
        </>
      )}
    </QueryView>
  )
}

function Sessions({ id }: { id: number }) {
  const sessions = useQuery((signal) => usersApi.sessions(id, signal))
  const [revoking, setRevoking] = useState<UserSession | "all">()
  const device = (session: UserSession) =>
    UserAgent.describe(session.user_agent) || t("未知设备")

  return (
    <QueryView query={sessions}>
      {(items) => (
        <>
          {items.length > 0 && (
            <div className="mb-3 flex justify-end">
              <Button variant="outline" onClick={() => setRevoking("all")}>
                {t("退出全部设备")}
              </Button>
            </div>
          )}
          <DataList
            label={t("登录设备")}
            rows={items}
            rowKey={(session) => session.id}
            empty={t("没有登录中的设备")}
            columns={[
              {
                header: t("设备"),
                cell: (session) => (
                  <bdi className="line-clamp-2">{device(session)}</bdi>
                ),
              },
              {
                header: t("登录端"),
                cell: (session) =>
                  session.audience === "admin" ? t("管理端") : t("用户端"),
              },
              { header: t("IP"), cell: ({ ip }) => <bdi>{ip}</bdi> },
              {
                header: t("登录时间"),
                cell: (session) => <DateTimeText iso={session.created_at} />,
              },
              {
                header: t("最近活动"),
                cell: (session) => <DateTimeText iso={session.last_seen_at} />,
              },
            ]}
            actions={(session) => (
              <Button
                size="sm"
                variant="outline"
                aria-label={t("退出 {{name}}", {
                  name: `${device(session)} ${session.ip}`,
                })}
                onClick={() => setRevoking(session)}
              >
                {t("退出")}
              </Button>
            )}
          />
          {revoking && (
            <ConfirmDialog
              title={
                revoking === "all" ? t("退出全部设备？") : t("退出该设备？")
              }
              description={t("退出后，需要重新登录才能使用。")}
              confirmLabel={t("退出")}
              onClose={() => setRevoking(undefined)}
              onConfirm={async () => {
                await usersApi.revokeSession(
                  id,
                  revoking === "all" ? undefined : revoking.id
                )
                setRevoking(undefined)
                Toast.success(t("已退出"))
                sessions.reload()
              }}
            />
          )}
        </>
      )}
    </QueryView>
  )
}
