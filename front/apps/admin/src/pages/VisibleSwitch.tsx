import { SwitchField } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { ApiError } from "@goboard/shared/lib/api-client"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

// 列表里直接切换是否显示或启用。onChange 成功后需要重新加载列表
export function VisibleSwitch({
  name,
  label = t("显示 {{name}}", { name }),
  visible,
  onChange,
}: {
  name: string
  label?: string
  visible: boolean
  onChange: (visible: boolean) => Promise<void>
}) {
  const [checked, setChecked] = useState(visible)
  const [loaded, setLoaded] = useState(visible)
  const [pending, setPending] = useState(false)
  if (loaded !== visible) {
    setLoaded(visible)
    setChecked(visible)
  }

  async function change(next: boolean) {
    // 不用 disabled，否则键盘焦点会丢失
    if (pending) return
    setChecked(next)
    setPending(true)
    try {
      await onChange(next)
    } catch (error) {
      setChecked(!next)
      Toast.error(ApiError.messageOf(error))
    } finally {
      setPending(false)
    }
  }

  return (
    <SwitchField
      label=""
      // 点击范围大于一行文字，用负边距避免撑高所在的行
      fieldClassName="-my-3 min-w-11 compact:-my-2 in-[dd]:justify-end"
      aria-label={label}
      checked={checked}
      aria-busy={pending}
      onChange={(event) => void change(event.target.checked)}
    />
  )
}
