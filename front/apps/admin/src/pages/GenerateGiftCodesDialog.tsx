import { FormModal } from "@goboard/shared/components/dialog"
import { InputField, SelectField } from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { newRequestId } from "../api/client"
import { giftCodesApi, type GiftTemplateOption } from "../api/gift-cards"
import { QuickExpiryField } from "./QuickExpiryField"

export function GenerateGiftCodesDialog({
  templates,
  templateId,
  onDone,
  onClose,
}: {
  // 可以选择的模板
  templates: GiftTemplateOption[]
  templateId?: number
  onDone: (batchId: number) => void
  onClose: () => void
}) {
  const [requestId] = useState(newRequestId)

  return (
    <FormModal
      title={t("生成兑换码")}
      submitLabel={t("生成")}
      onClose={onClose}
      onSubmit={async (values) => {
        const { batch_id } = await giftCodesApi.generate({
          request_id: requestId,
          template_id: values.number("template_id"),
          count: values.number("count"),
          prefix: values.text("prefix"),
          max_uses: values.number("max_uses"),
          expires_at: values.dateTime("expires_at"),
        })
        onDone(batch_id)
      }}
    >
      <SelectField
        fieldClassName="sm:col-span-2"
        label={t("模板", { context: "item" })}
        name="template_id"
        defaultValue={templateId ?? ""}
        required
      >
        <option value="" disabled>
          {t("请选择")}
        </option>
        {templates.map(({ id, name }) => (
          <option key={id} value={id}>
            {name}
          </option>
        ))}
      </SelectField>
      <InputField
        label={t("生成数量")}
        name="count"
        type="number"
        inputMode="numeric"
        min={1}
        max={10_000}
        required
      />
      <InputField
        label={t("前缀")}
        name="prefix"
        className="font-mono uppercase"
        autoComplete="off"
        autoCapitalize="characters"
        pattern="\s*[A-Za-z0-9]{0,10}\s*"
        title={t("字母和数字，最多 10 位")}
        defaultValue="GC"
      />
      <InputField
        label={t("每个可用次数")}
        name="max_uses"
        type="number"
        inputMode="numeric"
        min={1}
        max={1_000_000}
        defaultValue={1}
        required
      />
      <QuickExpiryField label={t("到期时间")} name="expires_at" />
    </FormModal>
  )
}
