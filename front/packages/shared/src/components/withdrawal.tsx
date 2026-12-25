import { msg, t } from "../lib/i18n"
import { Badge, type Tone } from "./status-badge"

export type WithdrawalStatus = "pending" | "approved" | "rejected"

export const withdrawalStatuses: Record<
  WithdrawalStatus,
  { tone: Tone; label: string }
> = {
  pending: { tone: "warning", label: msg("待审核") },
  approved: { tone: "good", label: msg("已通过") },
  rejected: { tone: "danger", label: msg("已驳回") },
}

export function WithdrawalStatusBadge({
  status,
}: {
  status: WithdrawalStatus
}) {
  const { tone, label } = withdrawalStatuses[status]
  return <Badge tone={tone}>{t(label)}</Badge>
}

// 收款账号上限，与后端一致
export const MAX_WITHDRAWAL_ACCOUNT = 255
