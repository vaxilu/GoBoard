import { Button, buttonVariants } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { QueryView } from "@goboard/shared/components/query-view"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import { I18n, t } from "@goboard/shared/lib/i18n"
import { QRCodeSVG } from "qrcode.react"
import { useEffect, useEffectEvent } from "react"

import { telegramApi } from "../api/telegram"
import { useCountdown } from "../use-countdown"

const CHECK_INTERVAL = 3000

export function TelegramBindModal({
  onBound,
  onClose,
}: {
  onBound: () => void
  onClose: () => void
}) {
  const binding = useQuery(() => telegramApi.createBinding())
  const account = useQuery((signal) => telegramApi.get(signal))
  const bound = account.data != null && account.data.telegram_id !== null
  const handleBound = useEffectEvent(onBound)

  useAutoRefresh(account, bound, CHECK_INTERVAL)
  useEffect(() => {
    if (bound) handleBound()
  }, [bound])

  return (
    <Modal title={t("绑定 Telegram")} className="max-w-sm" onClose={onClose}>
      <ModalBody>
        <QueryView query={binding}>
          {({ url, code, expires_at }) => (
            <BindingCode
              key={code}
              url={url}
              code={code}
              expiresAt={expires_at}
              onRenew={binding.reload}
            />
          )}
        </QueryView>
      </ModalBody>
    </Modal>
  )
}

function BindingCode({
  url,
  code,
  expiresAt,
  onRenew,
}: {
  url: string
  code: string
  expiresAt: string
  onRenew: () => void
}) {
  const seconds = useCountdown(Date.parse(expiresAt))
  const bot = new URL(url).pathname.slice(1)

  if (seconds === 0) {
    return (
      <div className="grid justify-items-center gap-4 py-8">
        <p role="status">{t("绑定码已失效")}</p>
        <Button onClick={onRenew}>{t("重新生成")}</Button>
      </div>
    )
  }
  return (
    <div className="grid justify-items-center gap-4">
      <p className="text-center text-sm wrap-anywhere">
        {t("在 Telegram 中打开 {{bot}}，点击“开始”。也可以用手机扫码，或把绑定命令发给它。", {
          bot: I18n.isolate(`@${bot}`),
        })}
      </p>
      <a
        href={url}
        target="_blank"
        rel="noreferrer"
        className={buttonVariants({ className: "w-full max-w-64" })}
      >
        {t("打开 Telegram")}
      </a>
      {/* 深色模式下仍用黑码白底，否则部分相机无法识别 */}
      <QRCodeSVG
        value={url}
        title={t("绑定二维码")}
        size={256}
        marginSize={4}
        className="h-auto max-h-[40dvh] w-full max-w-64 rounded-lg"
      />
      <p className="text-sm text-muted-foreground tabular-nums">
        {t("{{time}} 后失效，只能使用一次", {
          time: `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, "0")}`,
        })}
      </p>
      <CopyButton text={`/bind ${code}`} label={t("复制绑定命令")} />
    </div>
  )
}
