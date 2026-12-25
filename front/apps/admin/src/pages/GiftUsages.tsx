import { DataList } from "@goboard/shared/components/data-list"
import {
  GiftRewardList,
  type GiftReward,
} from "@goboard/shared/components/gift-reward"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { DateTimeText } from "@goboard/shared/components/page"
import { Pagination } from "@goboard/shared/components/pagination"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"

import { giftUsagesApi, type GiftTemplateOption } from "../api/gift-cards"
import { useListParams } from "../use-list-params"
import { TemplateFilter } from "./TemplateFilter"
import { UserLink } from "./UserLink"

export function GiftUsages({ templates }: { templates: GiftTemplateOption[] }) {
  const { params, page, setPage, setFilter } = useListParams()
  const filter = {
    q: params.get("q") ?? "",
    template_id: params.get("template_id") ?? "",
  }
  const usages = useQuery(
    (signal) => giftUsagesApi.list(page, filter, signal),
    JSON.stringify([page, filter])
  )

  return (
    <>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem]"
        count={filter.template_id ? 1 : 0}
        search={
          <SearchForm
            label={t("兑换码或邮箱")}
            value={filter.q}
            onSearch={(q) => setFilter("q", q)}
          />
        }
      >
        <TemplateFilter templates={templates} />
      </ListFilters>
      <QueryView query={usages}>
        {({ items, total }) => (
          <>
            <DataList
              name="gift-usages"
              label={t("使用记录")}
              rows={items}
              rowKey={(usage) => usage.id}
              empty={
                Object.values(filter).some(Boolean)
                  ? t("没有符合条件的使用记录")
                  : t("暂无使用记录")
              }
              columns={[
                {
                  header: t("用户", { context: "item" }),
                  cell: (usage) => (
                    <UserLink id={usage.user_id} email={usage.email} />
                  ),
                },
                {
                  header: t("兑换码", { context: "item" }),
                  key: "code",
                  cell: ({ code }) => (
                    <span className="font-mono text-xs wrap-anywhere">
                      {code}
                    </span>
                  ),
                },
                {
                  header: t("模板", { context: "item" }),
                  key: "template",
                  long: true,
                  cell: ({ template_name }) => <bdi>{template_name}</bdi>,
                },
                {
                  header: t("奖励"),
                  key: "reward",
                  long: true,
                  cell: ({ reward, plan_name, plan_days }) => (
                    <GiftRewardList
                      reward={reward}
                      plan={
                        plan_name
                          ? { name: plan_name, days: plan_days }
                          : undefined
                      }
                    />
                  ),
                },
                {
                  header: t("邀请人奖励"),
                  key: "inviter",
                  long: true,
                  cell: ({ inviter_id, inviter_email, inviter_reward }) =>
                    hasReward(inviter_reward) ? (
                      <>
                        <UserLink id={inviter_id} email={inviter_email} />
                        <GiftRewardList reward={inviter_reward} />
                      </>
                    ) : (
                      "—"
                    ),
                },
                {
                  header: t("节日奖励比例"),
                  key: "bonus",
                  hidden: true,
                  cell: ({ bonus_percent }) =>
                    bonus_percent > 100
                      ? I18n.percent(bonus_percent / 100)
                      : "—",
                },
                {
                  header: t("兑换时间"),
                  key: "created_at",
                  cell: ({ created_at }) => <DateTimeText iso={created_at} />,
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
    </>
  )
}

const hasReward = (reward: GiftReward) => Object.values(reward).some(Boolean)
