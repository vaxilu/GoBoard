import { SelectField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import type { GiftTemplateOption } from "../api/gift-cards"
import { useListParams } from "../use-list-params"

// 按模板筛选礼品卡的兑换码与使用记录
export function TemplateFilter({
  templates,
}: {
  templates: GiftTemplateOption[]
}) {
  const { params, setFilter } = useListParams()
  return (
    <SelectField
      label={t("模板", { context: "item" })}
      value={params.get("template_id") ?? ""}
      onChange={({ target }) => setFilter("template_id", target.value)}
    >
      <option value="">{t("全部")}</option>
      {templates.map(({ id, name }) => (
        <option key={id} value={id}>
          {name}
        </option>
      ))}
    </SelectField>
  )
}
