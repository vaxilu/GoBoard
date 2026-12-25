import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import {
  ConfirmDialog,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  FormError,
  InputField,
  TextareaField,
} from "@goboard/shared/components/fields"
import { PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { FormValues } from "@goboard/shared/lib/form-values"
import { msg, t } from "@goboard/shared/lib/i18n"
import { ArrowLeft } from "lucide-react"
import { useRef, useState, type FormEvent } from "react"
import { Link, useParams } from "react-router"

import {
  mailApi,
  mailTemplateLabels,
  type MailContent,
  type MailTemplate,
  type MailTemplateName,
} from "../api/mail"
import { UnsavedGuard } from "../UnsavedGuard"
import { TestMailModal } from "./TestMailModal"

const variableLabels: Record<string, string> = {
  name: msg("站点名称"),
  url: msg("用户端网址"),
  code: msg("验证码"),
  minutes: msg("有效分钟数"),
  subject: msg("主题"),
  content: msg("内容"),
  plan: msg("套餐"),
  expired_at: msg("到期时间"),
  percent: msg("已用百分比"),
  used: msg("已用流量"),
  limit: msg("流量上限"),
  // 同名变量在不同模板中含义不同时，键为“模板.变量”
  "mail_login.link": msg("登录链接"),
  "ticket_reply.link": msg("工单链接"),
}

export function MailTemplatePage() {
  const { name = "" } = useParams()
  const template = useQuery((signal) => mailApi.template(name, signal), name)

  return (
    <>
      <PageHeader
        title={t(mailTemplateLabels[name as MailTemplateName] ?? "邮件模板")}
      >
        <Button
          nativeButton={false}
          role={undefined}
          render={<Link to="/mail-templates" />}
          variant="outline"
        >
          <ArrowLeft className="rtl:-scale-x-100" />
          {t("返回列表")}
        </Button>
      </PageHeader>
      <QueryView query={template}>
        {(data) => (
          <TemplateForm
            // 重新加载后不重建表单，保留正在编辑的内容
            key={data.name}
            template={data}
            onChange={template.reload}
          />
        )}
      </QueryView>
    </>
  )
}

type Dialog =
  { kind: "preview"; mail: MailContent } | { kind: "test" | "restore" }

function TemplateForm({
  template: { name, subject, content, variables, customized },
  onChange,
}: {
  template: MailTemplate
  onChange: () => void
}) {
  const { pending, error, setError, run } = useAction()
  const [dialog, setDialog] = useState<Dialog>()
  const [saved, setSaved] = useState<MailContent>({ subject, content })
  const form = useRef<HTMLFormElement>(null)
  const close = () => setDialog(undefined)

  function read(): MailContent {
    const values = new FormValues(form.current!)
    return { subject: values.text("subject"), content: values.raw("content") }
  }

  function write(mail: MailContent) {
    for (const key of ["subject", "content"] as const) {
      const field = form.current!.elements.namedItem(key) as HTMLInputElement
      field.value = mail[key]
    }
    setSaved(mail)
  }

  function isDirty(): boolean {
    if (!form.current) return false
    const current = read()
    return (
      current.subject !== saved.subject || current.content !== saved.content
    )
  }

  function insert(variable: string) {
    const textarea = form.current!.elements.namedItem(
      "content"
    ) as HTMLTextAreaElement
    const { selectionStart, selectionEnd } = textarea
    textarea.setRangeText(
      `{{${variable}}}`,
      selectionStart,
      selectionEnd,
      "end"
    )
    textarea.focus()
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const input = read()
    void run(async () => {
      await mailApi.save(name, input)
      setSaved(input)
      Toast.success(t("已保存"))
      onChange()
    })
  }

  return (
    <Card>
      <CardContent>
        <form ref={form} className="grid gap-4" onSubmit={handleSubmit}>
          <InputField
            label={t("主题")}
            name="subject"
            defaultValue={subject}
            maxLength={255}
            required
          />
          <TextareaField
            label={t("内容（HTML）")}
            name="content"
            defaultValue={content}
            rows={18}
            className="font-mono"
            dir="ltr"
            required
          />
          <section className="grid gap-2">
            <h2 className="text-sm font-medium">{t("插入变量")}</h2>
            <ul className="flex flex-wrap gap-2">
              {[
                ...variables,
                { name: "name", required: false },
                { name: "url", required: false },
              ].map((variable) => (
                <li key={variable.name}>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => insert(variable.name)}
                  >
                    {t(
                      variableLabels[`${name}.${variable.name}`] ??
                        variableLabels[variable.name] ??
                        variable.name
                    )}
                    {variable.required && (
                      <span className="text-muted-foreground">
                        {t("（必填）")}
                      </span>
                    )}
                  </Button>
                </li>
              ))}
            </ul>
          </section>
          <FormError>{error}</FormError>
          <div className="flex flex-wrap gap-2 max-sm:grid">
            <Button type="submit" focusableWhenDisabled disabled={pending}>
              {pending ? t("提交中…") : t("保存")}
            </Button>
            <Button
              variant="outline"
              focusableWhenDisabled
              disabled={pending}
              onClick={() =>
                void run(async () =>
                  setDialog({
                    kind: "preview",
                    mail: await mailApi.preview(name, read()),
                  })
                )
              }
            >
              {t("预览")}
            </Button>
            <Button
              variant="outline"
              // 测试邮件使用已保存的模板
              onClick={() =>
                isDirty()
                  ? Toast.error(t("请先保存修改"))
                  : setDialog({ kind: "test" })
              }
            >
              {t("发送测试邮件")}
            </Button>
            {customized && (
              <Button
                variant="destructive"
                className="sm:ms-auto"
                onClick={() => setDialog({ kind: "restore" })}
              >
                {t("恢复默认")}
              </Button>
            )}
          </div>
        </form>
      </CardContent>
      <UnsavedGuard isDirty={isDirty} />
      {dialog?.kind === "preview" && (
        <PreviewModal mail={dialog.mail} onClose={close} />
      )}
      {dialog?.kind === "test" && (
        <TestMailModal template={name} onClose={close} />
      )}
      {dialog?.kind === "restore" && (
        <ConfirmDialog
          title={t("恢复默认模板？")}
          description={t("当前的主题和内容会被删除，无法恢复。")}
          confirmLabel={t("恢复默认")}
          onClose={close}
          onConfirm={async () => {
            await mailApi.restore(name)
            const { subject, content } = await mailApi.template(name)
            write({ subject, content })
            setError(undefined)
            close()
            Toast.success(t("已恢复默认"))
            onChange()
          }}
        />
      )}
    </Card>
  )
}

function PreviewModal({
  mail,
  onClose,
}: {
  mail: MailContent
  onClose: () => void
}) {
  return (
    <Modal title={t("预览")} className="max-w-3xl" onClose={onClose}>
      <ModalBody className="flex flex-col gap-3">
        <p className="font-medium wrap-anywhere">{mail.subject}</p>
        <iframe
          title={t("邮件内容")}
          // 禁止脚本、表单和跳转
          sandbox=""
          srcDoc={mail.content}
          className="h-[60dvh] w-full rounded-lg border bg-white sheet:min-h-0 sheet:flex-1"
        />
      </ModalBody>
    </Modal>
  )
}
