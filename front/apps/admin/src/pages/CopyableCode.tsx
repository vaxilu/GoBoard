import { CopyButton } from "@goboard/shared/components/copy-button"
import { t } from "@goboard/shared/lib/i18n"

// 列表里的券码或兑换码，带复制按钮
export function CopyableCode({ code }: { code: string }) {
  return (
    <span className="inline-flex max-w-full items-center gap-1">
      <span className="min-w-0 font-mono text-xs wrap-anywhere">{code}</span>
      {/* 点击范围大于一行文字，用负边距避免撑高所在的行 */}
      <span className="-my-3 shrink-0 compact:-my-2">
        <CopyButton iconOnly text={code} label={t("复制 {{code}}", { code })} />
      </span>
    </span>
  )
}
