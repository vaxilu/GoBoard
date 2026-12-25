import { Button, buttonVariants } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import { FormModal } from "@goboard/shared/components/dialog"
import { InputField, SelectField } from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import {
  DateTimeText,
  Details,
  PageHeader,
} from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import {
  withdrawalStatuses,
  WithdrawalStatusBadge,
} from "@goboard/shared/components/withdrawal"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState } from "react"
import { Link } from "react-router"

import { withdrawalsApi, type Withdrawal } from "../api/withdrawals"
import { useListParams } from "../use-list-params"

type Review = { action: "approve" | "reject"; withdrawal: Withdrawal }

export function WithdrawalsPage() {
  const { params, page, setPage, setFilter } = useListParams()
  // 默认只看待审核的，地址栏里 all 表示全部
  const status = params.get("status") ?? "pending"
  const filter = {
    q: params.get("q") ?? "",
    status: status === "all" ? "" : status,
  }
  const withdrawals = useQuery(
    (signal) => withdrawalsApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )
  const [review, setReview] = useState<Review>()

  return (
    <>
      <PageHeader title={t("提现审核")} />
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem]"
        count={status === "pending" ? 0 : 1}
        search={
          <SearchForm
            label={t("用户邮箱")}
            value={filter.q}
            onSearch={(text) => setFilter("q", text)}
          />
        }
      >
        <SelectField
          label={t("状态")}
          value={status}
          onChange={({ target }) => setFilter("status", target.value)}
        >
          {Object.entries(withdrawalStatuses).map(([value, { label }]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
          <option value="all">{t("全部")}</option>
        </SelectField>
      </ListFilters>
      <QueryView query={withdrawals}>
        {({ items, total }) => (
          <>
            <DataList
              name="withdrawals"
              label={t("提现")}
              rows={items}
              rowKey={({ id }) => id}
              empty={t("没有符合条件的提现")}
              columns={[
                {
                  header: t("用户邮箱"),
                  long: true,
                  cell: ({ user_id, email }) =>
                    user_id === null ? (
                      <bdi>{email}</bdi>
                    ) : (
                      <Link
                        to={`/users/${user_id}`}
                        className="inline-flex min-h-11 items-center underline underline-offset-4 compact:min-h-0"
                      >
                        <bdi>{email}</bdi>
                      </Link>
                    ),
                },
                {
                  header: t("金额"),
                  cell: ({ amount }) => Money.format(amount),
                },
                {
                  header: t("提现方式"),
                  key: "method",
                  long: true,
                  cell: ({ method }) => <bdi>{method}</bdi>,
                },
                {
                  header: t("收款账号"),
                  key: "account",
                  long: true,
                  cell: ({ account }) => <bdi>{account}</bdi>,
                },
                {
                  header: t("状态"),
                  key: "status",
                  cell: ({ status }) => (
                    <WithdrawalStatusBadge status={status} />
                  ),
                },
                {
                  header: t("申请时间"),
                  key: "created_at",
                  cell: ({ created_at }) => <DateTimeText iso={created_at} />,
                },
                {
                  header: t("审核时间"),
                  key: "reviewed_at",
                  hidden: true,
                  cell: ({ reviewed_at }) =>
                    reviewed_at === null ? (
                      "—"
                    ) : (
                      <DateTimeText iso={reviewed_at} />
                    ),
                },
                {
                  header: t("操作人"),
                  key: "operator",
                  long: true,
                  hidden: true,
                  cell: ({ operator_email }) => (
                    <bdi>{operator_email || "—"}</bdi>
                  ),
                },
                {
                  header: t("备注"),
                  key: "note",
                  long: true,
                  cell: ({ note }) => <bdi>{note || "—"}</bdi>,
                },
              ]}
              actions={(withdrawal) => (
                <>
                  {withdrawal.status === "pending" && (
                    <>
                      <Button
                        size="sm"
                        aria-label={t("通过 {{name}} 的提现", {
                          name: withdrawal.email,
                        })}
                        onClick={() =>
                          setReview({ action: "approve", withdrawal })
                        }
                      >
                        {t("通过")}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        aria-label={t("驳回 {{name}} 的提现", {
                          name: withdrawal.email,
                        })}
                        onClick={() =>
                          setReview({ action: "reject", withdrawal })
                        }
                      >
                        {t("驳回")}
                      </Button>
                    </>
                  )}
                  {/* 用户删除后工单也已删除 */}
                  {withdrawal.user_id !== null && (
                    <Link
                      to={`/tickets/${withdrawal.ticket_id}`}
                      aria-label={t("查看提现 {{id}} 的工单", {
                        id: withdrawal.id,
                      })}
                      className={buttonVariants({
                        variant: "outline",
                        size: "sm",
                      })}
                    >
                      {t("工单")}
                    </Link>
                  )}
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
      {review && (
        <ReviewModal
          review={review}
          onClose={() => setReview(undefined)}
          onDone={() => {
            setReview(undefined)
            withdrawals.reload()
          }}
        />
      )}
    </>
  )
}

function ReviewModal({
  review: { action, withdrawal },
  onDone,
  onClose,
}: {
  review: Review
  onDone: () => void
  onClose: () => void
}) {
  const approving = action === "approve"
  return (
    <FormModal
      title={approving ? t("通过提现") : t("驳回提现")}
      submitLabel={approving ? t("确认已打款") : t("驳回并退回佣金")}
      destructive={!approving}
      onClose={onClose}
      onSubmit={async (values) => {
        await withdrawalsApi.review(withdrawal.id, action, values.text("note"))
        onDone()
      }}
    >
      <div className="sm:col-span-2">
        <Details
          items={[
            [
              t("用户", { context: "item" }),
              <bdi className="select-all">{withdrawal.email}</bdi>,
            ],
            [t("金额"), Money.format(withdrawal.amount)],
            [t("提现方式"), <bdi>{withdrawal.method}</bdi>],
            [
              t("收款账号"),
              <bdi className="select-all">{withdrawal.account}</bdi>,
            ],
          ]}
        />
      </div>
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("备注（用户可见）")}
        name="note"
        maxLength={255}
        autoComplete="off"
      />
    </FormModal>
  )
}
