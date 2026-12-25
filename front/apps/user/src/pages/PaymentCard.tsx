import { Button, buttonVariants } from "@goboard/shared/components/button"
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { FormError } from "@goboard/shared/components/fields"
import { Details } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useMediaQuery } from "@goboard/shared/hooks/use-media-query"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { ApiError } from "@goboard/shared/lib/api-client"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { Money } from "@goboard/shared/lib/money"
import { QRCodeSVG } from "qrcode.react"
import { useState } from "react"

import { ordersApi, type OrderDetail, type PaymentOffer } from "../api/orders"

// 跳转期间按钮保持禁用的时间。从支付平台返回时页面可能原样恢复，之后需要能再次支付
const REDIRECT_TIME = 5000

export function PaymentCard({ order }: { order: OrderDetail }) {
  const offers = useQuery(
    (signal) => ordersApi.payments(order.order_no, signal),
    order.order_no,
  )

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t("支付方式")}</h2>
        </CardTitle>
      </CardHeader>
      <CardContent>
        <QueryView query={offers}>
          {(items) =>
            items.length === 0 ? (
              <p className="text-muted-foreground">{t("暂无可用的支付方式")}</p>
            ) : (
              <PaymentForm
                order={order}
                offers={items}
                onOutdated={offers.reload}
              />
            )
          }
        </QueryView>
      </CardContent>
    </Card>
  )
}

function PaymentForm({
  order,
  offers,
  onOutdated,
}: {
  order: OrderDetail
  offers: PaymentOffer[]
  onOutdated: () => void
}) {
  const [chosen, setChosen] = useState<number>()
  const [code, setCode] = useState<{ target: string; offer: PaymentOffer }>()
  const { pending, error, setError, run } = useAction()
  const offer = offers.find(({ id }) => id === chosen) ?? offers[0]!

  async function pay() {
    try {
      const checkout = await ordersApi.pay(order.order_no, {
        payment_id: offer.id,
        payable: offer.payable,
      })
      switch (checkout.kind) {
        case "qrcode":
          setCode({ target: checkout.target, offer })
          return
        case "redirect":
          window.location.assign(checkout.target)
          await new Promise((resolve) => setTimeout(resolve, REDIRECT_TIME))
          return
        default:
          return checkout.kind satisfies never
      }
    } catch (reason) {
      // 金额变化或支付方式停用时重新读取
      if (reason instanceof ApiError && reason.status === 409) onOutdated()
      setError(ApiError.messageOf(reason))
    }
  }

  return (
    <div className="grid gap-4">
      <fieldset className="grid min-w-0 gap-2" disabled={pending}>
        <legend className="sr-only">{t("支付方式")}</legend>
        {offers.map(({ id, name, icon_url }) => (
          <label
            key={id}
            className="relative flex min-h-11 cursor-pointer items-center gap-3 rounded-lg border border-input p-3 has-checked:border-primary has-checked:bg-primary/5 has-checked:ring-1 has-checked:ring-primary has-focus-visible:ring-3 has-focus-visible:ring-ring/60"
          >
            <input
              type="radio"
              name="payment"
              // 覆盖整个选项，便于触摸
              className="absolute inset-0 cursor-pointer appearance-none rounded-lg text-base outline-none"
              checked={id === offer.id}
              onChange={() => setChosen(id)}
            />
            {icon_url && (
              <img
                src={icon_url}
                alt=""
                className="size-6 shrink-0 object-contain"
              />
            )}
            <bdi className="min-w-0 font-medium wrap-anywhere">{name}</bdi>
          </label>
        ))}
      </fieldset>
      <div className="tabular-nums">
        <Details
          items={[
            [t("手续费"), Money.format(offer.handling_amount)],
            [
              t("应付总额"),
              <span className="text-lg font-semibold">
                {Money.format(offer.payable)}
              </span>,
            ],
            ...(offer.currency
              ? [[t("约合"), formatCharge(offer)] as [string, string]]
              : []),
          ]}
        />
      </div>
      <FormError>{error}</FormError>
      <Button disabled={pending} onClick={() => void run(pay)}>
        {pending ? t("提交中…") : t("立即支付")}
      </Button>
      {order.payment_name && order.transactions.length === 0 && (
        <p className="text-muted-foreground">
          {t("已完成付款时请稍候，到账后自动开通。")}
        </p>
      )}
      {code && (
        <PaymentCodeModal
          offer={code.offer}
          target={code.target}
          onClose={() => setCode(undefined)}
        />
      )}
    </div>
  )
}

// 以结算货币计的金额，货币代码与数字混排时需要隔离
function formatCharge({ charge, currency }: PaymentOffer): string {
  return I18n.isolate(`${charge} ${currency}`)
}

function PaymentCodeModal({
  offer,
  target,
  onClose,
}: {
  offer: PaymentOffer
  target: string
  onClose: () => void
}) {
  // 手机上无法扫描自己屏幕上的二维码，网址形式的内容可以直接打开支付应用
  const touch = useMediaQuery("(pointer: coarse)")

  return (
    <Modal title={t("扫码支付")} className="max-w-sm" onClose={onClose}>
      <ModalBody className="grid content-center justify-items-center gap-4 text-center">
        <p className="grid gap-1">
          <bdi className="text-sm wrap-anywhere text-muted-foreground">
            {offer.name}
          </bdi>
          <span className="text-2xl font-semibold wrap-anywhere tabular-nums">
            {Money.format(offer.payable)}
          </span>
          {offer.currency && (
            <span className="text-sm text-muted-foreground">
              {t("约合")} {formatCharge(offer)}
            </span>
          )}
        </p>
        {/* 深色模式下仍用黑码白底，否则部分应用无法识别 */}
        <QRCodeSVG
          value={target}
          title={t("付款二维码")}
          size={256}
          marginSize={4}
          className="h-auto max-h-[50dvh] w-full max-w-72 rounded-lg"
        />
        {touch && /^https?:\/\//.test(target) && (
          <a
            href={target}
            rel="noreferrer"
            className={buttonVariants({ className: "w-full max-w-72" })}
          >
            {t("打开支付应用")}
          </a>
        )}
        <p role="status" className="text-sm text-muted-foreground">
          {t("等待付款…")}
        </p>
      </ModalBody>
    </Modal>
  )
}
