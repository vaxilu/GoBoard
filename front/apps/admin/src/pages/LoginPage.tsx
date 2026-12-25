import { Button } from "@goboard/shared/components/button"
import { CopyButton } from "@goboard/shared/components/copy-button"
import { Modal, ModalBody } from "@goboard/shared/components/dialog"
import { LoginForm } from "@goboard/shared/components/login-form"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import { auth } from "../api/client"

const command = "goboard create-admin admin@example.com"

export function LoginPage() {
  const [forgot, setForgot] = useState(false)

  return (
    <LoginForm title={t("登录管理后台")} auth={auth}>
      <Button
        variant="link"
        className="mt-2 w-full"
        onClick={() => setForgot(true)}
      >
        {t("忘记密码")}
      </Button>
      {forgot && (
        <Modal title={t("忘记密码")} onClose={() => setForgot(false)}>
          <ModalBody className="grid content-start justify-items-start gap-3 text-sm">
            <p>{t("把命令中的邮箱换成你的邮箱，在服务器上执行，然后用显示的新密码登录。")}</p>
            <code
              dir="ltr"
              className="w-full rounded-lg bg-muted p-3 wrap-anywhere select-all"
            >
              {command}
            </code>
            <CopyButton text={command} label={t("复制命令")} />
          </ModalBody>
        </Modal>
      )}
    </LoginForm>
  )
}
