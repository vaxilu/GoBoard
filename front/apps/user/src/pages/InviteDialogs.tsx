import { CopyButton } from "@goboard/shared/components/copy-button"
import {
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  InputField,
  MoneyField,
  SelectField,
} from "@goboard/shared/components/fields"
import { MAX_WITHDRAWAL_ACCOUNT } from "@goboard/shared/components/withdrawal"
import { t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { QRCodeSVG } from "qrcode.react"

import { invitesApi } from "../api/invites"

// balance 是佣金余额，单位分
export type InviteDialog =
  | { kind: "qr"; code: string }
  | { kind: "transfer"; balance: number }
  | { kind: "withdraw"; balance: number; min: number; methods: string[] }

export function InviteDialogs({
  dialog,
  onDone,
  onClose,
}: {
  dialog: InviteDialog
  // message 是成功提示
  onDone: (message: string) => void
  onClose: () => void
}) {
  switch (dialog.kind) {
    case "qr":
      return <InviteQrCode code={dialog.code} onClose={onClose} />
    case "transfer":
      return (
        <FormModal
          title={t("佣金转入余额")}
          submitLabel={t("转入")}
          onClose={onClose}
          onSubmit={async (values) => {
            await invitesApi.transfer(values.cents("amount") ?? 0)
            onDone(t("已转入余额"))
          }}
        >
          <p className="text-sm sm:col-span-2">
            {t("可转入 {{amount}}，转入后不能提现。", {
              amount: Money.format(dialog.balance),
            })}
          </p>
          <MoneyField
            fieldClassName="sm:col-span-2"
            label={t("金额")}
            name="amount"
            required
            defaultCents={dialog.balance}
          />
        </FormModal>
      )
    case "withdraw":
      return (
        <FormModal
          title={t("申请提现")}
          submitLabel={t("提交")}
          onClose={onClose}
          onSubmit={async (values) => {
            await invitesApi.withdraw({
              amount: values.cents("amount") ?? 0,
              method: values.text("method"),
              account: values.text("account"),
            })
            onDone(t("已提交提现申请"))
          }}
        >
          <p className="text-sm sm:col-span-2">
            {t("可提现 {{amount}}，最低 {{min}}。", {
              amount: Money.format(dialog.balance),
              min: Money.format(dialog.min),
            })}
          </p>
          <MoneyField
            label={t("金额")}
            name="amount"
            required
            defaultCents={dialog.balance}
          />
          <SelectField label={t("提现方式")} name="method">
            {dialog.methods.map((method) => (
              <option key={method}>{method}</option>
            ))}
          </SelectField>
          <InputField
            fieldClassName="sm:col-span-2"
            label={t("收款账号")}
            name="account"
            required
            maxLength={MAX_WITHDRAWAL_ACCOUNT}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
          />
        </FormModal>
      )
    default:
      return dialog satisfies never
  }
}

function InviteQrCode({
  code,
  onClose,
}: {
  code: string
  onClose: () => void
}) {
  const url = invitesApi.link(code)
  return (
    <Modal title={t("邀请二维码")} className="max-w-sm" onClose={onClose}>
      <ModalBody className="grid content-start justify-items-center gap-4">
        {/* 深色模式下仍用黑码白底，否则部分相机无法识别 */}
        <QRCodeSVG
          value={url}
          title={t("邀请二维码")}
          size={256}
          marginSize={4}
          className="h-auto max-h-[50dvh] w-full max-w-64 rounded-lg"
        />
        <p
          dir="ltr"
          className="w-full rounded-lg bg-muted p-3 font-mono text-sm break-all select-all"
        >
          {url}
        </p>
        <CopyButton text={url} label={t("复制链接")} />
      </ModalBody>
    </Modal>
  )
}
