import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import {
  ConfirmDialog,
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import { InputField, SwitchField } from "@goboard/shared/components/fields"
import { MarkdownField } from "@goboard/shared/components/markdown-field"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { TagsField } from "@goboard/shared/components/tags-field"
import { useQuery } from "@goboard/shared/hooks/use-query"
import { t } from "@goboard/shared/lib/i18n"
import { useState } from "react"

import {
  noticesApi,
  type Notice,
  type NoticeDetail,
  type NoticeInput,
} from "../api/notices"
import { useListParams } from "../use-list-params"
import { VisibleSwitch } from "./VisibleSwitch"

type NoticeDialog =
  | { kind: "create" }
  | { kind: "edit"; notice: Notice }
  | { kind: "delete"; notice: Notice }

export function NoticesPage() {
  const { params, setFilter } = useListParams()
  const q = params.get("q") ?? ""
  const query = useQuery((signal) => noticesApi.list(signal))
  const [dialog, setDialog] = useState<NoticeDialog>()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  return (
    <>
      <PageHeader title={t("公告")}>
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建公告")}
        </Button>
      </PageHeader>
      <SearchForm
        className="mb-4 max-w-sm"
        label={t("标题")}
        value={q}
        onSearch={(value) => setFilter("q", value)}
      />
      <QueryView query={query}>
        {(notices) => (
          <DataList
            // 筛选变化后，进行中的排序不再对应列表内容
            key={q}
            label={t("公告")}
            rows={notices.filter(({ title }) =>
              title.toLowerCase().includes(q.toLowerCase())
            )}
            rowKey={(notice) => notice.id}
            empty={q === "" ? t("暂无公告") : t("没有符合条件的公告")}
            onReorder={async (ids) => {
              await noticesApi.sort(notices, ids)
              query.reload()
            }}
            columns={[
              { header: t("标题"), cell: (notice) => notice.title },
              {
                header: t("显示"),
                cell: (notice) => (
                  <VisibleSwitch
                    name={notice.title}
                    visible={notice.visible}
                    onChange={async (visible) => {
                      await noticesApi.setVisible(notice.id, visible)
                      query.reload()
                    }}
                  />
                ),
              },
              {
                header: t("弹窗"),
                cell: (notice) => (notice.popup ? t("是") : t("否")),
              },
              {
                header: t("标签"),
                long: true,
                cell: (notice) => notice.tags.join(" · ") || "—",
              },
              {
                header: t("更新时间"),
                cell: (notice) => <DateTimeText iso={notice.updated_at} />,
              },
            ]}
            actions={(notice) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: notice.title })}
                  onClick={() => setDialog({ kind: "edit", notice })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  aria-label={t("删除 {{name}}", { name: notice.title })}
                  onClick={() => setDialog({ kind: "delete", notice })}
                >
                  {t("删除")}
                </Button>
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && (
        <NoticeDialogs dialog={dialog} onDone={done} onClose={close} />
      )}
    </>
  )
}

interface DialogProps {
  onDone: () => void
  onClose: () => void
}

function NoticeDialogs({
  dialog,
  ...props
}: DialogProps & { dialog: NoticeDialog }) {
  switch (dialog.kind) {
    case "create":
      return <NoticeForm {...props} />
    case "edit":
      return <ExistingNotice id={dialog.notice.id} {...props} />
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除公告“{{name}}”？", { name: dialog.notice.title })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={props.onClose}
          onConfirm={async () => {
            await noticesApi.delete(dialog.notice.id)
            props.onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}

function ExistingNotice({ id, ...props }: DialogProps & { id: number }) {
  const notice = useQuery((signal) => noticesApi.get(id, signal))

  if (notice.data) return <NoticeForm notice={notice.data} {...props} />
  return (
    <Modal title={t("编辑公告")} className="max-w-4xl" onClose={props.onClose}>
      <ModalBody>
        <QueryView query={notice}>{() => null}</QueryView>
      </ModalBody>
    </Modal>
  )
}

function NoticeForm({
  notice,
  onDone,
  onClose,
}: DialogProps & { notice?: NoticeDetail }) {
  return (
    <FormModal
      title={notice ? t("编辑公告") : t("新建公告")}
      className="max-w-4xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input: NoticeInput = {
          title: values.text("title"),
          content: values.raw("content"),
          image_url: values.text("image_url"),
          tags: values.list("tags"),
          popup: values.checked("popup"),
          visible: values.checked("visible"),
        }
        if (notice) await noticesApi.update(notice.id, input)
        else await noticesApi.create(input)
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("标题")}
        name="title"
        maxLength={120}
        required
        defaultValue={notice?.title}
      />
      <InputField
        label={t("图片地址")}
        name="image_url"
        type="url"
        placeholder="https://"
        defaultValue={notice?.image_url}
      />
      <TagsField
        label={t("标签")}
        name="tags"
        maxLength={20}
        defaultValues={notice?.tags}
      />
      <SwitchField
        label={t("显示")}
        name="visible"
        defaultChecked={notice?.visible ?? true}
      />
      <SwitchField
        label={t("弹窗显示")}
        name="popup"
        defaultChecked={notice?.popup}
      />
      <MarkdownField
        fieldClassName="sm:col-span-2"
        label={t("内容")}
        name="content"
        required
        defaultValue={notice?.content}
      />
    </FormModal>
  )
}
