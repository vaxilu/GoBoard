import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import {
  ConfirmDialog,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import { FormError, TextareaField } from "@goboard/shared/components/fields"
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
  subscribeTemplateLabels,
  subscribeTemplatesApi,
  type SubscribeTemplate,
  type SubscribeTemplateName,
} from "../api/subscribe-templates"
import { UnsavedGuard } from "../UnsavedGuard"

const variableLabels: Record<string, string> = {
  nodes: msg("节点名称"),
  proxies: msg("节点配置"),
  site_name: msg("站点名称"),
  subscribe_url: msg("订阅地址"),
  subscribe_host: msg("订阅域名"),
  subscribe_info: msg("流量信息"),
}

export function SubscribeTemplatePage() {
  const { name = "" } = useParams()
  const template = useQuery(
    (signal) => subscribeTemplatesApi.get(name, signal),
    name
  )

  return (
    <>
      <PageHeader
        title={t("{{name}} 订阅模板", {
          name: subscribeTemplateLabels[name as SubscribeTemplateName] ?? "",
        }).trim()}
      >
        <Button
          nativeButton={false}
          role={undefined}
          render={<Link to="/subscribe-templates" />}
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

function TemplateForm({
  template: { name, content, variables, customized },
  onChange,
}: {
  template: SubscribeTemplate
  onChange: () => void
}) {
  const { pending, error, setError, run } = useAction()
  const [preview, setPreview] = useState<string>()
  const [restoring, setRestoring] = useState(false)
  const [saved, setSaved] = useState(content)
  const form = useRef<HTMLFormElement>(null)

  const read = () => new FormValues(form.current!).raw("content")
  const isDirty = () => form.current !== null && read() !== saved

  const field = () =>
    form.current!.elements.namedItem("content") as HTMLTextAreaElement

  function insert(variable: string) {
    const textarea = field()
    const { selectionStart, selectionEnd } = textarea
    textarea.setRangeText(`{{${variable}}}`, selectionStart, selectionEnd, "end")
    textarea.focus()
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const input = read()
    void run(async () => {
      await subscribeTemplatesApi.save(name, input)
      setSaved(input)
      Toast.success(t("已保存"))
      onChange()
    })
  }

  return (
    <Card>
      <CardContent>
        <form ref={form} className="grid gap-4" onSubmit={handleSubmit}>
          <TextareaField
            label={t("模板内容")}
            name="content"
            defaultValue={content}
            rows={24}
            className="font-mono"
            dir="ltr"
            required
          />
          <p className="text-sm text-muted-foreground">
            {t(
              "在代理组中，单独一项 {{nodes}} 代表全部节点，{{pattern}} 代表名称匹配的节点。",
              { nodes: "{{nodes}}", pattern: "/HK|JP/" }
            )}{" "}
            {t(
              "{{exclude}} 排除名称匹配的节点，{{fallback}} 在没有匹配的节点时使用。",
              { exclude: "!/HK|JP/", fallback: "else:DIRECT" }
            )}
          </p>
          <section className="grid gap-2">
            <h2 className="text-sm font-medium">{t("插入变量")}</h2>
            <ul className="flex flex-wrap gap-2">
              {variables.map((variable) => (
                <li key={variable}>
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => insert(variable)}
                  >
                    {t(variableLabels[variable] ?? variable)}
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
                  setPreview(
                    (await subscribeTemplatesApi.preview(name, read())).content
                  )
                )
              }
            >
              {t("预览")}
            </Button>
            {customized && (
              <Button
                variant="destructive"
                className="sm:ms-auto"
                onClick={() => setRestoring(true)}
              >
                {t("恢复默认")}
              </Button>
            )}
          </div>
        </form>
      </CardContent>
      <UnsavedGuard isDirty={isDirty} />
      {preview !== undefined && (
        <Modal
          title={t("预览")}
          className="max-w-4xl"
          onClose={() => setPreview(undefined)}
        >
          <ModalBody>
            <pre
              dir="ltr"
              className="text-xs break-all whitespace-pre-wrap"
              // 内容可能很长，需要能用键盘滚动
              tabIndex={0}
            >
              {preview}
            </pre>
          </ModalBody>
        </Modal>
      )}
      {restoring && (
        <ConfirmDialog
          title={t("恢复默认模板？")}
          description={t("当前的模板内容会被删除，无法恢复。")}
          confirmLabel={t("恢复默认")}
          onClose={() => setRestoring(false)}
          onConfirm={async () => {
            await subscribeTemplatesApi.restore(name)
            const { content } = await subscribeTemplatesApi.get(name)
            field().value = content
            setSaved(content)
            setError(undefined)
            setRestoring(false)
            Toast.success(t("已恢复默认"))
            onChange()
          }}
        />
      )}
    </Card>
  )
}
