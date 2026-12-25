import { PageHeader } from "@goboard/shared/components/page"
import { Tabs } from "@goboard/shared/components/tabs"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { giftTemplatesApi } from "../api/gift-cards"
import { GiftCodes } from "./GiftCodes"
import { GiftStatsView } from "./GiftStatsView"
import { GiftTemplates } from "./GiftTemplates"
import { GiftUsages } from "./GiftUsages"

export function GiftCardsPage() {
  // 生成兑换码时的选项，以及兑换码与使用记录的筛选条件
  const templates = useQuery((signal) => giftTemplatesApi.options(signal))
  const options = templates.data ?? []

  return (
    <>
      <PageHeader title={t("礼品卡")} />
      <Tabs
        label={t("礼品卡")}
        tabs={[
          {
            value: "templates",
            label: t("模板"),
            content: () => <GiftTemplates onChange={templates.refresh} />,
          },
          {
            value: "codes",
            label: t("兑换码"),
            content: () => <GiftCodes templates={options} />,
          },
          {
            value: "usages",
            label: t("使用记录"),
            content: () => <GiftUsages templates={options} />,
          },
          {
            value: "stats",
            label: t("统计"),
            content: () => <GiftStatsView />,
          },
        ]}
      />
    </>
  )
}
