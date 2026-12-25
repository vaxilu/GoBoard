import { ConfirmDialog } from "@goboard/shared/components/dialog"
import type { Ticket } from "@goboard/shared/components/ticket"
import { t } from "@goboard/shared/lib/i18n"

import { ticketsApi } from "../api/tickets"

export function CloseTicketDialog({
  ticket: { id, subject },
  onDone,
  onClose,
}: {
  ticket: Ticket
  onDone: () => void
  onClose: () => void
}) {
  return (
    <ConfirmDialog
      title={t("关闭工单“{{subject}}”？", { subject })}
      description={t("关闭后不能继续回复，也不能重新打开。")}
      confirmLabel={t("关闭工单")}
      onClose={onClose}
      onConfirm={async () => {
        await ticketsApi.close(id)
        onDone()
      }}
    />
  )
}
