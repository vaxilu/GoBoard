import { FormModal } from "@goboard/shared/components/dialog"
import { InputField } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"

import { auth } from "../api/client"
import { mailApi, type MailTemplateName } from "../api/mail"

export function TestMailModal({
  template,
  onClose,
}: {
  template: MailTemplateName
  onClose: () => void
}) {
  const { data: profile } = useQuery((signal) => auth.profile(signal))

  return (
    <FormModal
      title={t("发送测试邮件")}
      submitLabel={t("发送")}
      onClose={onClose}
      onSubmit={async (values) => {
        await mailApi.test(template, values.text("email"))
        Toast.success(t("测试邮件已发送"))
        onClose()
      }}
    >
      <InputField
        // 读取到当前账号后重建，填入默认收件人
        key={profile?.email}
        fieldClassName="sm:col-span-2"
        label={t("收件邮箱")}
        name="email"
        type="email"
        defaultValue={profile?.email}
        required
      />
    </FormModal>
  )
}
