import { MultiSelectField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"

import type { Plan } from "../api/plans"

// 多选套餐。已删除的套餐仍列出，避免保存后悄悄变成不限定
export function PlansField({
  label,
  name,
  plans,
  defaultValues = [],
}: {
  label: string
  name: string
  plans: Pick<Plan, "id" | "name">[]
  defaultValues?: number[]
}) {
  const deleted = defaultValues.filter(
    (id) => !plans.some((plan) => plan.id === id)
  )
  return (
    <MultiSelectField
      label={label}
      name={name}
      options={[
        ...plans.map(({ id, name }) => ({ value: id, label: name })),
        ...deleted.map((id) => ({
          value: id,
          label: t("已删除的套餐 {{id}}", { id }),
        })),
      ]}
      defaultValues={defaultValues}
    />
  )
}
