import { Button } from "@goboard/shared/components/button"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { Toast } from "@goboard/shared/components/toast"
import { UnbindTelegramField } from "@goboard/shared/components/unbind-telegram-field"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { subscriptionApi } from "../api/subscription"
import { telegramApi } from "../api/telegram"

export function ResetSubscriptionButton({ onReset }: { onReset?: () => void }) {
  const [confirming, setConfirming] = useState(false)

  return (
    <>
      <Button variant="destructive" onClick={() => setConfirming(true)}>
        {t("重置订阅")}
      </Button>
      {confirming && (
        <ResetDialog onReset={onReset} onClose={() => setConfirming(false)} />
      )}
    </>
  )
}

function ResetDialog({
  onReset,
  onClose,
}: {
  onReset?: () => void
  onClose: () => void
}) {
  const telegram = useQuery((signal) => telegramApi.get(signal))
  // 绑定状态尚未读取到时也解除，避免原来的机器人取得新地址
  const [unbind, setUnbind] = useState(true)

  return (
    <ConfirmDialog
      title={t("重置订阅？")}
      description={t(
        "重置后，当前订阅地址和已导入的节点立即失效，需要重新导入订阅。"
      )}
      confirmLabel={t("重置")}
      onConfirm={async () => {
        await subscriptionApi.reset(unbind)
        onClose()
        Toast.success(t("订阅已重置"))
        onReset?.()
      }}
      onClose={onClose}
    >
      <UnbindTelegramField
        account={telegram}
        checked={unbind}
        onChange={({ target }) => setUnbind(target.checked)}
      />
    </ConfirmDialog>
  )
}
