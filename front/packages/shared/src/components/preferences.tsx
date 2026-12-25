import { Languages, Monitor, Moon, Sun } from "lucide-react"
import { useSyncExternalStore, type ReactNode } from "react"
import { cn } from "cn"

import { Appearance, type AppearanceMode } from "../lib/appearance"
import { I18n, languageNames, msg, t } from "../lib/i18n"
import { buttonVariants } from "./button"
import { Toast } from "./toast"

const modes: Record<AppearanceMode, string> = {
  light: msg("浅色"),
  dark: msg("深色"),
  system: msg("跟随系统"),
}

// 语言与外观两个按钮
export function Preferences() {
  const mode = useSyncExternalStore(Appearance.subscribe, Appearance.get)

  return (
    <>
      <ChoiceButton
        label={t("语言")}
        icon={<Languages />}
        value={I18n.language}
        options={I18n.languages.map((value) => [value, languageNames[value]])}
        onChange={(value) =>
          I18n.change(value).catch(() =>
            Toast.error(t("语言加载失败，请稍后重试"))
          )
        }
      />
      <ChoiceButton
        label={t("外观")}
        icon={
          mode === "light" ? <Sun /> : mode === "dark" ? <Moon /> : <Monitor />
        }
        value={mode}
        options={(["light", "dark", "system"] as const).map((value) => [
          value,
          t(modes[value]),
        ])}
        onChange={Appearance.set}
      />
    </>
  )
}

function ChoiceButton<Value extends string>({
  label,
  icon,
  value,
  options,
  onChange,
}: {
  label: string
  icon: ReactNode
  value: Value
  options: [Value, string][]
  onChange: (value: Value) => void
}) {
  return (
    <span
      title={label}
      className={cn(
        buttonVariants({ variant: "ghost", size: "icon" }),
        "relative focus-within:ring-3 focus-within:ring-ring/60"
      )}
    >
      {icon}
      {/* 原生下拉框透明地盖在图标上，登录页和首屏不必加载菜单组件 */}
      <select
        aria-label={label}
        value={value}
        onChange={(event) => onChange(event.target.value as Value)}
        className="absolute -inset-px cursor-pointer appearance-none text-base opacity-0"
      >
        {options.map(([option, name]) => (
          <option key={option} value={option}>
            {name}
          </option>
        ))}
      </select>
    </span>
  )
}
