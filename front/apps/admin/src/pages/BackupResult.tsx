import { Badge } from "@goboard/shared/components/status-badge"
import { t } from "@goboard/shared/lib/i18n"

import { backupFailures, type Backup } from "../api/backups"

export function BackupResult({ backup }: { backup: Backup }) {
  if (backup.failure === "") return <Badge tone="good">{t("成功")}</Badge>
  return (
    <>
      <Badge tone="danger">{t("失败")}</Badge>{" "}
      <span className="whitespace-normal">
        {t(backupFailures[backup.failure])}
      </span>
    </>
  )
}
