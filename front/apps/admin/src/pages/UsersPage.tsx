import { ActionMenu } from "@goboard/shared/components/action-menu"
import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { Badge, StatusBadge } from "@goboard/shared/components/status-badge"
import { TrafficMeter } from "@goboard/shared/components/traffic-meter"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { DateTime } from "@goboard/shared/lib/date-time"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Selections, type Selection } from "@goboard/shared/lib/list-state"
import { Money } from "@goboard/shared/lib/money"
import { ReturnPath } from "@goboard/shared/lib/return-path"
import { useState } from "react"
import { Link, useLocation, useNavigate } from "react-router"

import { groupsApi } from "../api/groups"
import { plansApi } from "../api/plans"
import {
  usersApi,
  UserScopes,
  type UserCondition,
  type UserFilter,
} from "../api/users"
import { SubscribeUrl } from "../subscribe-url"
import { useListParams } from "../use-list-params"
import { UserConditions } from "../user-conditions"
import { LastOnline } from "./LastOnline"
import {
  batchLabels,
  UserBatchDialogs,
  UserBatches,
  useUserBatches,
  type BatchDialog,
} from "./UserBatches"
import { UserDialogs, type UserDialog } from "./UserDialogs"
import { UserFilters } from "./UserFilters"

const batchActions = [
  "extend",
  "set_plan",
  "reset_traffic",
  "reset_subscription",
  "ban",
  "unban",
] as const

// 距离到期或到期后的整天数
function expiryDistance(iso: string): string {
  const days = DateTime.daysUntil(iso)
  if (days >= 1) return t("剩余 {{count}} 天", { count: Math.floor(days) })
  if (days > 0) return t("剩余不足 1 天")
  if (days > -1) return t("已过期不足 1 天")
  return t("已过期 {{count}} 天", { count: Math.floor(-days) })
}

export function UsersPage() {
  const { params, page, sort, setPage, setFilters, setSort } = useListParams()
  const order = params.get("sort") ?? ""
  const navigate = useNavigate()
  const location = useLocation()
  // 离开页面后不保留
  const [secrets, setSecrets] = useState<UserCondition[]>([])
  const filter: UserFilter = {
    q: params.get("q") ?? "",
    plan_id: Number(params.get("plan_id")) || null,
    status: params.get("status") ?? "",
    match: params.get("match") === "any" ? "any" : "all",
    conditions: [
      ...UserConditions.split(UserConditions.parse(params.get("conditions")))
        .open,
      ...secrets,
    ],
  }
  const filterKey = JSON.stringify(filter)
  const users = useQuery(
    (signal) => usersApi.list(page, filter, order, signal),
    JSON.stringify([page, order, filterKey])
  )
  const plans = useQuery((signal) => plansApi.list(signal))
  const groups = useQuery((signal) => groupsApi.list(signal))
  const batches = useUserBatches()
  const [dialog, setDialog] = useState<UserDialog>()
  const [batch, setBatch] = useState<BatchDialog>()
  const close = () => setDialog(undefined)

  // 选择只对选择时的筛选条件有效，条件变化后视为没有选择
  const [picked, setPicked] = useState({
    filterKey,
    selection: Selections.none,
  })
  const selection =
    picked.filterKey === filterKey ? picked.selection : Selections.none
  const select = (selection: Selection) => setPicked({ filterKey, selection })

  function changeFilters(values: Record<string, string>) {
    if (values.conditions === undefined) {
      setFilters(values)
      return
    }
    const { open, secret } = UserConditions.split(
      UserConditions.parse(values.conditions)
    )
    setSecrets(secret)
    setFilters({ ...values, conditions: UserConditions.stringify(open) })
  }

  return (
    <>
      <PageHeader title={t("用户")}>
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            disabled={!plans.data}
            onClick={() => setDialog({ kind: "generate" })}
          >
            {t("批量生成")}
          </Button>
          <Button
            disabled={!plans.data}
            onClick={() => setDialog({ kind: "create" })}
          >
            {t("新建用户")}
          </Button>
        </div>
      </PageHeader>
      <UserFilters
        filter={filter}
        options={{ plans: plans.data ?? [], groups: groups.data ?? [] }}
        onChange={changeFilters}
      />
      <UserBatches batches={batches} onFinish={users.reload} />
      <QueryView query={users}>
        {({ items, total }) => (
          <>
            <DataList
              name="users"
              label={t("用户")}
              rows={items}
              rowKey={(user) => user.id}
              empty={t("没有符合条件的用户")}
              sort={sort}
              onSort={setSort}
              selection={{
                value: selection,
                onChange: select,
                total,
                actions: (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => setBatch("export")}
                    >
                      {t("导出")}
                    </Button>
                    <ActionMenu
                      showLabel
                      label={t("批量操作")}
                      actions={[
                        ...batchActions.map((action) => ({
                          label: t(batchLabels[action]),
                          onSelect: () => setBatch(action),
                        })),
                        {
                          label: t("群发邮件"),
                          onSelect: () => setBatch("mail"),
                        },
                        {
                          label: t(batchLabels.delete),
                          destructive: true,
                          onSelect: () => setBatch("delete"),
                        },
                      ]}
                    />
                  </>
                ),
              }}
              columns={[
                {
                  header: t("邮箱"),
                  key: "email",
                  sortable: true,
                  cell: (user) => (
                    <span className="inline-flex flex-wrap items-center gap-x-2">
                      <Link
                        to={`/users/${user.id}`}
                        state={ReturnPath.state(location)}
                        className="-my-2.5 inline-block py-2.5 hover:underline compact:my-0 compact:py-0"
                      >
                        <bdi>{user.email}</bdi>
                      </Link>
                      {user.is_admin && (
                        <Badge tone="neutral">{t("管理员")}</Badge>
                      )}
                    </span>
                  ),
                },
                {
                  header: t("用户 ID"),
                  key: "id",
                  sortable: true,
                  hidden: true,
                  cell: (user) => user.id,
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: (user) => <StatusBadge status={user.status} />,
                },
                {
                  header: t("套餐", { context: "item" }),
                  key: "plan",
                  long: true,
                  cell: (user) => user.plan_name ?? "—",
                },
                {
                  header: t("权限组"),
                  key: "group",
                  long: true,
                  hidden: true,
                  cell: (user) => user.group_name ?? "—",
                },
                {
                  header: t("流量"),
                  key: "traffic_used",
                  sortable: true,
                  cell: (user) =>
                    user.plan_id === null ? (
                      "—"
                    ) : (
                      <TrafficMeter
                        className="min-w-36"
                        used={user.upload + user.download}
                        limit={user.traffic_limit}
                      />
                    ),
                },
                {
                  header: t("到期时间"),
                  key: "expired_at",
                  sortable: true,
                  cell: (user) =>
                    user.plan_id === null ? (
                      "—"
                    ) : user.expired_at === null ? (
                      t("长期有效")
                    ) : (
                      <>
                        <DateTimeText iso={user.expired_at} />
                        <span className="block text-xs text-muted-foreground">
                          {expiryDistance(user.expired_at)}
                        </span>
                      </>
                    ),
                },
                {
                  header: t("下次重置"),
                  key: "next_reset_at",
                  hidden: true,
                  cell: (user) =>
                    user.next_reset_at === null ? (
                      t("不重置")
                    ) : (
                      <DateTimeText iso={user.next_reset_at} />
                    ),
                },
                {
                  header: t("在线设备"),
                  key: "online_devices",
                  sortable: true,
                  cell: (user) => (
                    <span className="inline-block min-w-16">
                      {`${I18n.number(user.online_devices)} / ${user.device_limit === null ? t("不限") : I18n.number(user.device_limit)}`}
                    </span>
                  ),
                },
                {
                  header: t("余额"),
                  key: "balance",
                  sortable: true,
                  cell: (user) => Money.format(user.balance),
                },
                {
                  header: t("佣金余额"),
                  key: "commission_balance",
                  sortable: true,
                  hidden: true,
                  cell: (user) => Money.format(user.commission_balance),
                },
                {
                  header: t("备注"),
                  key: "remarks",
                  long: true,
                  hidden: true,
                  cell: (user) => user.remarks || "—",
                },
                {
                  header: t("最近登录"),
                  key: "last_login_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) =>
                    user.last_login_at === null ? (
                      "—"
                    ) : (
                      <DateTimeText iso={user.last_login_at} />
                    ),
                },
                {
                  header: t("最后在线"),
                  key: "last_online_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) => <LastOnline user={user} />,
                },
                {
                  header: t("注册时间"),
                  key: "created_at",
                  sortable: true,
                  hidden: true,
                  cell: (user) => <DateTimeText iso={user.created_at} />,
                },
              ]}
              actions={(user) => (
                <>
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={!plans.data}
                    aria-label={t("编辑 {{name}}", { name: user.email })}
                    onClick={() => setDialog({ kind: "edit", user })}
                  >
                    {t("编辑")}
                  </Button>
                  <ActionMenu
                    label={t("更多操作 {{name}}", { name: user.email })}
                    actions={[
                      {
                        label: t("复制订阅地址"),
                        onSelect: () => void SubscribeUrl.copy(user.id),
                      },
                      {
                        label: t("邀请的用户"),
                        onSelect: () =>
                          void navigate(
                            UserConditions.link("inviter_id", user.id)
                          ),
                      },
                      {
                        label: t("流量记录"),
                        onSelect: () =>
                          void navigate(`/users/${user.id}?tab=traffic`, {
                            state: ReturnPath.state(location),
                          }),
                      },
                      {
                        label: t("修改密码"),
                        onSelect: () => setDialog({ kind: "password", user }),
                      },
                      {
                        label: t("分配订单"),
                        onSelect: () =>
                          setDialog({ kind: "assign-order", user }),
                      },
                      {
                        label: t("查看订单"),
                        onSelect: () =>
                          void navigate(`/orders?user_id=${user.id}`),
                      },
                      {
                        label: t("调整余额"),
                        onSelect: () => setDialog({ kind: "balance", user }),
                      },
                      {
                        label: t("重置流量"),
                        onSelect: () =>
                          setDialog({ kind: "reset-traffic", user }),
                      },
                      {
                        label: t("重置订阅"),
                        onSelect: () =>
                          setDialog({ kind: "reset-subscription", user }),
                      },
                      {
                        label: t("删除"),
                        destructive: true,
                        onSelect: () => setDialog({ kind: "delete", user }),
                      },
                    ]}
                  />
                </>
              )}
            />
            <Pagination
              page={page}
              total={total}
              onChange={setPage}
            />
          </>
        )}
      </QueryView>
      {dialog && (
        <UserDialogs
          dialog={dialog}
          plans={plans.data ?? []}
          onDone={() => {
            close()
            users.reload()
          }}
          onClose={close}
        />
      )}
      {batch && users.data && (
        <UserBatchDialogs
          dialog={batch}
          scope={UserScopes.of(selection, filter)}
          count={Selections.count(selection, users.data.total)}
          plans={plans.data ?? []}
          onStart={() => {
            setBatch(undefined)
            select(Selections.none)
            batches.reload()
          }}
          onClose={() => setBatch(undefined)}
        />
      )}
    </>
  )
}
