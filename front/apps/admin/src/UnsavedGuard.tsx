import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { t } from "@goboard/shared/lib/i18n"
import { useEffect, useEffectEvent } from "react"
import { useBlocker } from "react-router"

// 有未保存的修改时，离开页面前提醒
export function UnsavedGuard({ isDirty }: { isDirty: () => boolean }) {
  const blocker = useBlocker(
    ({ currentLocation: from, nextLocation: to }) =>
      (from.pathname !== to.pathname || from.search !== to.search) && isDirty()
  )

  const onUnload = useEffectEvent((event: BeforeUnloadEvent) => {
    if (isDirty()) event.preventDefault()
  })
  useEffect(() => {
    const listener = (event: BeforeUnloadEvent) => onUnload(event)
    window.addEventListener("beforeunload", listener)
    return () => window.removeEventListener("beforeunload", listener)
  }, [])

  // 保存期间已经要求离开，保存成功后直接离开
  useEffect(() => {
    if (blocker.state === "blocked" && !isDirty()) blocker.proceed()
  })

  if (blocker.state !== "blocked") return null
  return (
    <ConfirmDialog
      title={t("有未保存的修改")}
      description={t("离开后，这些修改不会保留。")}
      confirmLabel={t("离开")}
      onClose={blocker.reset}
      onConfirm={async () => blocker.proceed()}
    />
  )
}
