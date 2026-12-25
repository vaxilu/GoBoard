import { Button } from "@goboard/shared/components/button"
import {
  FormError,
  InputField,
  SelectField,
} from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { signInApi, type CodePurpose } from "../api/sign-in"
import { useCountdown } from "../use-countdown"
import type { Captcha } from "./captcha"

const RESEND_SECONDS = 60

// 用 values.text("email") 读取。suffixes 不为空时只能从中选择邮箱后缀
export function EmailField({ suffixes = [] }: { suffixes?: string[] }) {
  if (suffixes.length > 0) return <SuffixedEmail suffixes={suffixes} />
  return (
    <InputField
      label={t("邮箱")}
      name="email"
      type="email"
      autoComplete="username"
      data-email
      required
    />
  )
}

function SuffixedEmail({ suffixes }: { suffixes: string[] }) {
  const [local, setLocal] = useState("")
  const [suffix, setSuffix] = useState(suffixes[0]!)

  // 粘贴或自动填充完整邮箱时拆开，后缀不在列表中则保留原文，由浏览器提示
  function handleChange(value: string) {
    const [name, domain] = value.trim().split("@")
    const known = suffixes.find((item) => item === domain?.toLowerCase())
    if (known) setSuffix(known)
    setLocal(known ? name! : value)
  }

  return (
    <div className="grid grid-cols-2 gap-2 max-[22rem]:grid-cols-1 max-[22rem]:gap-4">
      <InputField
        label={t("邮箱")}
        value={local}
        onChange={({ target }) => handleChange(target.value)}
        pattern="\s*[^@\s]+\s*"
        title={t("请填写 @ 之前的部分，并选择后缀")}
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
        data-email
        required
      />
      <SelectField
        label={t("邮箱后缀")}
        value={suffix}
        onChange={({ target }) => setSuffix(target.value)}
      >
        {suffixes.map((item) => (
          <option key={item} value={item}>
            @{item}
          </option>
        ))}
      </SelectField>
      <input type="hidden" name="email" value={`${local.trim()}@${suffix}`} />
    </div>
  )
}

// 邮箱验证码，与 EmailField 放在同一个表单里。用 values.text("email_code") 读取
export function EmailCodeField({
  purpose,
  captcha,
}: {
  purpose: CodePurpose
  captcha: Captcha
}) {
  const { pending, error, run } = useAction()
  const [resendAt, setResendAt] = useState(0)
  const seconds = useCountdown(resendAt)

  function send(form: HTMLFormElement) {
    const email = form.querySelector<HTMLInputElement>("[data-email]")!
    if (!email.reportValidity()) return
    void run(async () => {
      const address = new FormValues(form).text("email")
      await signInApi.sendCode(purpose, address, await captcha.token())
      setResendAt(Date.now() + RESEND_SECONDS * 1000)
      Toast.success(
        purpose === "register"
          ? t("验证码已发送，请查收邮件")
          : t("如果该邮箱已注册，你会收到验证码")
      )
    })
  }

  return (
    <div className="grid gap-2">
      <div className="flex items-end gap-2">
        <InputField
          fieldClassName="flex-1"
          label={t("邮箱验证码")}
          name="email_code"
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="\s*[0-9]{8}\s*"
          title={t("请填写邮件中的 8 位数字")}
          required
        />
        <Button
          variant="outline"
          className="min-w-28 tabular-nums"
          disabled={pending || seconds > 0}
          onClick={({ currentTarget }) => send(currentTarget.form!)}
        >
          {pending
            ? t("发送中…")
            : seconds > 0
              ? t("{{count}} 秒后重发", { count: seconds })
              : t("获取验证码")}
        </Button>
      </div>
      <FormError>{error}</FormError>
    </div>
  )
}
