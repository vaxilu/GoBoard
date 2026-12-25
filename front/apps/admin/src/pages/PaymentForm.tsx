import { FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MaskedSecretField,
  MoneyField,
  SelectField,
  SwitchField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { useState } from "react"

import {
  paymentsApi,
  type Gateway,
  type GatewayField,
  type Payment,
  type PaymentInput,
} from "../api/payments"
import { useSiteSettings } from "../site-settings"

export function PaymentForm({
  payment,
  gateways,
  onDone,
  onClose,
}: {
  payment?: Payment
  gateways: Gateway[]
  onDone: () => void
  onClose: () => void
}) {
  const { site } = useSiteSettings()
  const [code, setCode] = useState(payment?.gateway ?? gateways[0]!.code)
  const gateway = gateways.find((item) => item.code === code)!
  const [currency, setCurrency] = useState(
    () => payment?.currency ?? defaultCurrency(gateway),
  )

  return (
    <FormModal
      title={payment ? t("编辑支付方式") : t("新建支付方式")}
      className="max-w-2xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input: PaymentInput = {
          name: values.text("name"),
          icon_url: values.text("icon_url"),
          gateway: code,
          config: Object.fromEntries(
            gateway.fields.map(({ key }) => [
              key,
              values.text(`config.${key}`),
            ]),
          ),
          notify_origin: values.text("notify_origin"),
          fee_fixed: values.cents("fee_fixed") ?? 0,
          fee_rate: values.cents("fee_rate") ?? 0,
          exchange_rate: values.text("exchange_rate"),
          enabled: values.checked("enabled"),
        }
        if (payment) await paymentsApi.update(payment.id, input)
        else await paymentsApi.create(input)
        onDone()
      }}
    >
      {payment && (
        <p className="text-sm text-muted-foreground sm:col-span-2">
          {t("更换商户或密钥请新建支付方式，否则已发起的付款无法到账。")}
        </p>
      )}
      <InputField
        label={t("名称")}
        name="name"
        maxLength={64}
        required
        defaultValue={payment?.name}
      />
      <SelectField
        label={t("支付平台")}
        value={code}
        disabled={payment !== undefined}
        onChange={({ target }) => {
          setCode(target.value)
          setCurrency(
            defaultCurrency(
              gateways.find((item) => item.code === target.value)!,
            ),
          )
        }}
      >
        {gateways.map((item) => (
          <option key={item.code} value={item.code}>
            {item.name}
          </option>
        ))}
      </SelectField>
      {gateway.fields.map((field) => (
        <ConfigField
          // 切换支付平台后不保留填写的内容
          key={`${code}.${field.key}`}
          field={field}
          value={payment?.config[field.key] ?? field.default}
          onCurrencyChange={setCurrency}
        />
      ))}
      {site && currency !== "" && currency !== site.currency && (
        <InputField
          label={t("汇率（1 {{from}} 折合的 {{to}}）", {
            from: site.currency,
            to: currency,
          })}
          name="exchange_rate"
          inputMode="decimal"
          autoComplete="off"
          required
          defaultValue={payment?.exchange_rate}
        />
      )}
      <MoneyField
        label={t("固定手续费")}
        name="fee_fixed"
        defaultCents={payment?.fee_fixed ?? 0}
      />
      <InputField
        label={t("百分比手续费")}
        name="fee_rate"
        inputMode="decimal"
        autoComplete="off"
        pattern={Money.pattern}
        suffix="%"
        title={t("请输入百分比，最多两位小数")}
        defaultValue={Money.toInput(payment?.fee_rate ?? 0)}
      />
      <InputField
        label={t("图标地址")}
        name="icon_url"
        type="url"
        placeholder="https://"
        defaultValue={payment?.icon_url}
      />
      <InputField
        label={t("回调域名（留空使用用户端网址）")}
        name="notify_origin"
        type="url"
        placeholder="https://"
        defaultValue={payment?.notify_origin}
      />
      <SwitchField
        label={t("启用")}
        name="enabled"
        defaultChecked={payment?.enabled ?? true}
      />
    </FormModal>
  )
}

function defaultCurrency({ currency, fields }: Gateway): string {
  return (
    currency || (fields.find(({ kind }) => kind === "currency")?.default ?? "")
  )
}

function ConfigField({
  field: { key, label, kind, required, options },
  value,
  onCurrencyChange,
}: {
  field: GatewayField
  value: string
  onCurrencyChange: (currency: string) => void
}) {
  const props = {
    label,
    name: `config.${key}`,
    required,
    defaultValue: value,
  }
  switch (kind) {
    case "text":
      return <InputField autoComplete="off" {...props} />
    case "long":
      return (
        <TextareaField
          fieldClassName="sm:col-span-2"
          className="font-mono"
          {...props}
        />
      )
    case "url":
      return <InputField type="url" placeholder="https://" {...props} />
    case "secret":
      return <MaskedSecretField {...props} />
    case "currency":
      if (options.length > 0) {
        return (
          <SelectField
            {...props}
            onChange={({ target }) => onCurrencyChange(target.value)}
          >
            {options.map((code) => (
              <option key={code}>{code}</option>
            ))}
          </SelectField>
        )
      }
      return (
        <InputField
          autoComplete="off"
          autoCapitalize="characters"
          maxLength={10}
          {...props}
          onChange={({ target }) =>
            onCurrencyChange(target.value.trim().toUpperCase())
          }
        />
      )
    default:
      return kind satisfies never
  }
}
