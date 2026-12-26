import { Badge } from "@goboard/shared/components/status-badge"
import { Button, buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { DataList } from "@goboard/shared/components/data-list"
import { EmptyState } from "@goboard/shared/components/empty-state"
import { FormError } from "@goboard/shared/components/fields"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { StatCard } from "@goboard/shared/components/stat-card"
import { Tabs } from "@goboard/shared/components/tabs"
import { Toast } from "@goboard/shared/components/toast"
import { WithdrawalStatusBadge } from "@goboard/shared/components/withdrawal"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { Paging } from "@goboard/shared/lib/paging"
import { Clock, Coins, Users, Wallet } from "lucide-react"
import { useId, useState } from "react"
import { Link, useSearchParams } from "react-router"

import {
  invitesApi,
  type Commission,
  type InviteOverview,
  type Withdrawal,
} from "../api/invites"
import type { PrivateConfig } from "../api/site"
import { usePrivateConfig } from "../site-config"
import { InviteDialogs, type InviteDialog } from "./InviteDialogs"

export function InvitesPage() {
  const overview = useQuery((signal) => invitesApi.overview(signal))
  const config = usePrivateConfig()
  const [dialog, setDialog] = useState<InviteDialog>()
  // 提现后递增，使记录重新读取
  const [version, setVersion] = useState(0)
  const [, setParams] = useSearchParams()

  return (
    <>
      <PageHeader title={t("我的邀请")} />
      <QueryView query={overview}>
        {(data) => (
          <div className="grid gap-4">
            <Stats data={data} estimated={config?.distribution_enabled} />
            <div className="flex flex-wrap items-center gap-2 empty:hidden">
              {data.commission_balance > 0 && (
                <Button
                  onClick={() =>
                    setDialog({
                      kind: "transfer",
                      balance: data.commission_balance,
                    })
                  }
                >
                  {t("转入余额")}
                </Button>
              )}
              {config?.withdraw_enabled && (
                <WithdrawButton
                  data={data}
                  min={config.withdraw_min}
                  onClick={() =>
                    setDialog({
                      kind: "withdraw",
                      balance: data.commission_balance,
                      min: config.withdraw_min,
                      methods: config.withdraw_methods,
                    })
                  }
                />
              )}
            </div>
            <div className="grid gap-4 lg:grid-cols-[2fr_1fr]">
              <Codes
                data={data}
                onShowQr={(code) => setDialog({ kind: "qr", code })}
                onGenerated={overview.refresh}
              />
              <Rules data={data} config={config} />
            </div>
          </div>
        )}
      </QueryView>
      <div className="mt-6">
        <Tabs
          key={version}
          label={t("记录")}
          tabs={[
            {
              value: "commissions",
              label: t("佣金记录"),
              content: () => <Commissions />,
            },
            {
              value: "withdrawals",
              label: t("提现记录"),
              content: () => <Withdrawals />,
            },
          ]}
        />
      </div>
      {dialog && (
        <InviteDialogs
          dialog={dialog}
          onClose={() => setDialog(undefined)}
          onDone={(message) => {
            setDialog(undefined)
            if (dialog.kind === "withdraw") setParams({ tab: "withdrawals" })
            Toast.success(message)
            overview.refresh()
            setVersion((value) => value + 1)
          }}
        />
      )}
    </>
  )
}

// 不能申请时禁用，并在旁边说明原因
function WithdrawButton({
  data,
  min,
  onClick,
}: {
  data: InviteOverview
  min: number
  onClick: () => void
}) {
  const reasonId = useId()
  const least = Math.max(min, 1)
  const reason = data.withdrawal_pending
    ? t("有待审核的提现，审核后可再次申请")
    : data.commission_balance < least
      ? t("佣金余额满 {{amount}} 可提现", { amount: Money.format(least) })
      : undefined
  return (
    <>
      <Button
        variant="outline"
        disabled={reason !== undefined}
        aria-describedby={reason && reasonId}
        onClick={onClick}
      >
        {t("申请提现")}
      </Button>
      {reason && (
        <span id={reasonId} className="text-sm text-muted-foreground">
          {reason}
        </span>
      )}
    </>
  )
}

// estimated 表示确认中的佣金在发放时才按分销比例确定
function Stats({
  data,
  estimated,
}: {
  data: InviteOverview
  estimated: boolean | undefined
}) {
  return (
    <ul className="grid grid-cols-2 gap-3 md:gap-4 lg:grid-cols-4">
      <StatCard
        icon={Wallet}
        label={t("佣金余额")}
        value={Money.format(data.commission_balance)}
      />
      <StatCard
        icon={Clock}
        label={estimated ? t("确认中（预计）") : t("确认中")}
        value={Money.format(data.pending)}
      />
      <StatCard
        icon={Coins}
        label={t("累计佣金")}
        value={Money.format(data.earned)}
      />
      <StatCard
        icon={Users}
        label={t("邀请的用户")}
        value={I18n.number(data.invitee_count)}
      />
    </ul>
  )
}

function Codes({
  data,
  onShowQr,
  onGenerated,
}: {
  data: InviteOverview
  onShowQr: (code: string) => void
  onGenerated: () => void
}) {
  const { pending, error, run } = useAction()
  const [page, setPage] = useState(Paging.first)
  const shown = page.slice(data.codes)
  const available = data.codes.filter(({ used }) => !used).length
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex min-h-11 flex-wrap items-center justify-between gap-3">
          <h2>{t("邀请链接")}</h2>
          {available < data.code_limit && (
            <Button
              variant="outline"
              disabled={pending}
              onClick={() =>
                void run(async () => {
                  await invitesApi.generate()
                  setPage((page) => page.to(1))
                  onGenerated()
                })
              }
            >
              {t("生成邀请码")}
            </Button>
          )}
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-4">
        <FormError>{error}</FormError>
        {data.codes.length > 0 && data.code_limit === 0 && (
          <p className="text-sm">{t("暂不能生成邀请码")}</p>
        )}
        {!data.code_reusable && available + data.code_limit > 0 && (
          <p className="text-sm">{t("每个链接只能邀请一人")}</p>
        )}
        {data.codes.length === 0 ? (
          <EmptyState>
            {data.code_limit === 0 ? t("暂不能生成邀请码") : t("暂无邀请码")}
          </EmptyState>
        ) : (
          <ul className="grid divide-y">
            {shown.map(({ code, visits, created_at, used }) => (
              <li
                key={code}
                className="flex flex-wrap items-center justify-between gap-3 py-3 first:pt-0 last:pb-0"
              >
                <div className="min-w-0 text-sm">
                  <p className="font-mono text-base font-medium">
                    <bdi>{code}</bdi>
                  </p>
                  <p className="flex flex-wrap gap-x-4 text-muted-foreground">
                    <span>{t("访问 {{count}} 次", { count: visits })}</span>
                    <DateTimeText iso={created_at} />
                  </p>
                </div>
                {used ? (
                  <Badge tone="neutral">{t("已使用")}</Badge>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    <CopyButton
                      text={invitesApi.link(code)}
                      label={t("复制链接")}
                    />
                    <Button
                      variant="outline"
                      aria-label={t("{{code}} 的二维码", { code })}
                      onClick={() => onShowQr(code)}
                    >
                      {t("二维码")}
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
        <Pagination
          page={page}
          total={data.codes.length}
          label={t("邀请码分页")}
          onChange={setPage}
        />
      </CardContent>
    </Card>
  )
}

function Rules({
  data,
  config,
}: {
  data: InviteOverview
  config: PrivateConfig | undefined
}) {
  const [l1, l2, l3] = config?.distribution_enabled
    ? config.distribution_rates
    : [100, 0, 0]
  // 二、三级的佣金总额由直接邀请人的比例决定，因此只能说明占其中的多少
  const lower = (percent: number) =>
    t("下级所得佣金总额的 {{rate}}", { rate: I18n.percent(percent / 100) })
  const rows: [string, string][] = [
    [
      t("直接邀请"),
      // 分销比例是佣金总额的百分比，换算成占实付金额的比例
      t("实付金额的 {{rate}}", {
        rate: I18n.percent((data.commission_rate * l1) / 10_000, 2),
      }),
    ],
    [
      t("直接邀请的计佣订单"),
      data.first_order_only ? t("仅首笔订单") : t("每笔订单"),
    ],
  ]
  if (l2 > 0) rows.push([t("二级"), lower(l2)])
  if (l3 > 0) rows.push([t("三级"), lower(l3)])
  if (l2 + l3 > 0) rows.push([t("二、三级的计佣订单"), t("由下级的规则决定")])
  rows.push([
    t("到账时间"),
    data.auto_confirm
      ? t("订单完成 {{count}} 天后", { count: data.hold_days })
      : t("审核后到账"),
  ])
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t("佣金规则")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent className="grid gap-3">
        <Details items={rows} />
        {config && !config.withdraw_enabled && (
          <p className="text-sm">{t("佣金直接存入余额")}</p>
        )}
      </CardContent>
    </Card>
  )
}

function Commissions() {
  const [page, setPage] = useState(Paging.first)
  const commissions = useQuery(
    (signal) => invitesApi.commissions(page, signal),
    String(page)
  )
  return (
    <QueryView query={commissions}>
      {({ items, total }) => (
        <>
          <DataList<Commission>
            label={t("佣金记录")}
            rows={items}
            rowKey={({ id }) => id}
            empty={t("暂无佣金记录")}
            columns={[
              {
                header: t("时间"),
                cell: ({ created_at }) => <DateTimeText iso={created_at} />,
              },
              {
                header: t("用户", { context: "item" }),
                long: true,
                cell: ({ email }) => <bdi>{email}</bdi>,
              },
              {
                header: t("订单号"),
                long: true,
                cell: ({ order_no }) => (
                  <span className="font-mono text-xs">{order_no}</span>
                ),
              },
              {
                header: t("订单金额"),
                cell: ({ order_amount }) => Money.format(order_amount),
              },
              {
                header: t("级别", { context: "commission" }),
                cell: ({ level }) => I18n.number(level),
              },
              {
                header: t("佣金"),
                cell: ({ amount }) => Money.format(amount),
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

function Withdrawals() {
  const [page, setPage] = useState(Paging.first)
  const withdrawals = useQuery(
    (signal) => invitesApi.withdrawals(page, signal),
    String(page)
  )
  return (
    <QueryView query={withdrawals}>
      {({ items, total }) => (
        <>
          <DataList<Withdrawal>
            label={t("提现记录")}
            rows={items}
            rowKey={({ id }) => id}
            empty={t("暂无提现记录")}
            columns={[
              {
                header: t("申请时间"),
                cell: ({ created_at }) => <DateTimeText iso={created_at} />,
              },
              {
                header: t("金额"),
                cell: ({ amount }) => Money.format(amount),
              },
              {
                header: t("状态"),
                cell: ({ status }) => <WithdrawalStatusBadge status={status} />,
              },
              {
                header: t("提现方式"),
                long: true,
                cell: ({ method }) => <bdi>{method}</bdi>,
              },
              {
                header: t("收款账号"),
                long: true,
                cell: ({ account }) => <bdi>{account}</bdi>,
              },
              {
                header: t("备注"),
                long: true,
                cell: ({ note }) => <bdi>{note || "—"}</bdi>,
              },
            ]}
            actions={({ id, ticket_id }) => (
              <Link
                to={`/tickets/${ticket_id}`}
                aria-label={t("查看提现 {{id}} 的工单", { id })}
                className={buttonVariants({ variant: "outline", size: "sm" })}
              >
                {t("工单")}
              </Link>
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
  )
}
