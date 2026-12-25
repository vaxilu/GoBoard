import { Button } from "@goboard/shared/components/button"
import { DataList } from "@goboard/shared/components/data-list"
import {
  ConfirmDialog,
  FormModal,
  Modal,
  ModalBody,
} from "@goboard/shared/components/dialog"
import {
  InputField,
  SelectField,
  SwitchField,
} from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import {
  MarkdownField,
  type MarkdownTool,
} from "@goboard/shared/components/markdown-field"
import { Markdown } from "@goboard/shared/components/markdown"
import { DateTimeText, PageHeader } from "@goboard/shared/components/page"
import { QueryView } from "@goboard/shared/components/query-view"
import { SearchForm } from "@goboard/shared/components/search-form"
import { useQuery } from "@goboard/shared/hooks/use-query"
import {
  I18n,
  languageNames,
  msg,
  t,
  type Language,
} from "@goboard/shared/lib/i18n"
import { Binary, Globe, Link2, LockKeyhole, Percent } from "lucide-react"
import { useState } from "react"

import {
  AccessMarks,
  knowledgeApi,
  type Article,
  type ArticleDetail,
  type ArticleInput,
} from "../api/knowledge"
import { useListParams } from "../use-list-params"
import { VisibleSwitch } from "./VisibleSwitch"

const tools: MarkdownTool[] = [
  { label: msg("站点名称"), icon: Globe, before: "{{siteName}}" },
  { label: msg("订阅地址"), icon: Link2, before: "{{subscribeUrl}}" },
  {
    label: msg("URL 编码的订阅地址"),
    icon: Percent,
    before: "{{urlEncodeSubscribeUrl}}",
  },
  {
    label: msg("Base64 编码的订阅地址"),
    icon: Binary,
    before: "{{safeBase64SubscribeUrl}}",
  },
  {
    label: msg("仅订阅有效的用户可见"),
    icon: LockKeyhole,
    before: "<!--access start-->\n",
    after: "\n<!--access end-->",
  },
]

const languages = Object.entries(languageNames)

type ArticleDialog =
  | { kind: "create" }
  | { kind: "edit"; article: Article }
  | { kind: "delete"; article: Article }

export function KnowledgePage() {
  const { params, setFilter } = useListParams()
  const q = params.get("q") ?? ""
  const language = params.get("language") ?? ""
  const category = params.get("category") ?? ""
  const query = useQuery((signal) => knowledgeApi.list(signal))
  const [dialog, setDialog] = useState<ArticleDialog>()
  const categories = [
    ...new Set(query.data?.map(({ category }) => category)),
  ].sort()
  const close = () => setDialog(undefined)
  const done = () => {
    close()
    query.reload()
  }

  return (
    <>
      <PageHeader title={t("知识库")}>
        <Button onClick={() => setDialog({ kind: "create" })}>
          {t("新建文章")}
        </Button>
      </PageHeader>
      <ListFilters
        className="lg:grid-cols-[minmax(0,24rem)_12rem_12rem]"
        count={[category, language].filter(Boolean).length}
        search={
          <SearchForm
            label={t("标题")}
            value={q}
            onSearch={(value) => setFilter("q", value)}
          />
        }
      >
        <SelectField
          label={t("分类")}
          value={category}
          onChange={(event) => setFilter("category", event.target.value)}
        >
          <option value="">{t("全部")}</option>
          {(category === "" || categories.includes(category)
            ? categories
            : [category, ...categories]
          ).map((name) => (
            <option key={name} value={name}>
              {name}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("语言")}
          value={language}
          onChange={(event) => setFilter("language", event.target.value)}
        >
          <option value="">{t("全部")}</option>
          {languages.map(([value, name]) => (
            <option key={value} value={value}>
              {name}
            </option>
          ))}
        </SelectField>
      </ListFilters>
      <QueryView query={query}>
        {(articles) => (
          <DataList
            // 筛选变化后，进行中的排序不再对应列表内容
            key={JSON.stringify([q, language, category])}
            label={t("知识库")}
            rows={articles.filter(
              (article) =>
                article.title.toLowerCase().includes(q.toLowerCase()) &&
                (language === "" || article.language === language) &&
                (category === "" || article.category === category)
            )}
            rowKey={(article) => article.id}
            empty={
              articles.length === 0 ? t("暂无文章") : t("没有符合条件的文章")
            }
            onReorder={async (ids) => {
              await knowledgeApi.sort(articles, ids)
              query.reload()
            }}
            columns={[
              { header: t("标题"), cell: (article) => article.title },
              {
                header: t("显示"),
                cell: (article) => (
                  <VisibleSwitch
                    name={article.title}
                    visible={article.visible}
                    onChange={async (visible) => {
                      await knowledgeApi.setVisible(article.id, visible)
                      query.reload()
                    }}
                  />
                ),
              },
              {
                header: t("分类"),
                long: true,
                cell: (article) => article.category,
              },
              {
                header: t("语言"),
                cell: (article) => languageNames[article.language],
              },
              {
                header: t("更新时间"),
                cell: (article) => <DateTimeText iso={article.updated_at} />,
              },
            ]}
            actions={(article) => (
              <>
                <Button
                  size="sm"
                  variant="outline"
                  aria-label={t("编辑 {{name}}", { name: article.title })}
                  onClick={() => setDialog({ kind: "edit", article })}
                >
                  {t("编辑")}
                </Button>
                <Button
                  size="sm"
                  variant="destructive"
                  aria-label={t("删除 {{name}}", { name: article.title })}
                  onClick={() => setDialog({ kind: "delete", article })}
                >
                  {t("删除")}
                </Button>
              </>
            )}
          />
        )}
      </QueryView>
      {dialog && (
        <ArticleDialogs
          dialog={dialog}
          categories={categories}
          defaults={{ language: language || I18n.source, category }}
          onDone={done}
          onClose={close}
        />
      )}
    </>
  )
}

interface DialogProps {
  categories: string[]
  // 新建文章时的初始值
  defaults: { language: string; category: string }
  onDone: () => void
  onClose: () => void
}

function ArticleDialogs({
  dialog,
  ...props
}: DialogProps & { dialog: ArticleDialog }) {
  switch (dialog.kind) {
    case "create":
      return <ArticleForm {...props} />
    case "edit":
      return <ExistingArticle id={dialog.article.id} {...props} />
    case "delete":
      return (
        <ConfirmDialog
          title={t("删除文章“{{name}}”？", { name: dialog.article.title })}
          description={t("删除后无法恢复。")}
          confirmLabel={t("删除")}
          onClose={props.onClose}
          onConfirm={async () => {
            await knowledgeApi.delete(dialog.article.id)
            props.onDone()
          }}
        />
      )
    default:
      return dialog satisfies never
  }
}

function ExistingArticle({ id, ...props }: DialogProps & { id: number }) {
  const article = useQuery((signal) => knowledgeApi.get(id, signal))

  if (article.data) return <ArticleForm article={article.data} {...props} />
  return (
    <Modal title={t("编辑文章")} className="max-w-4xl" onClose={props.onClose}>
      <ModalBody>
        <QueryView query={article}>{() => null}</QueryView>
      </ModalBody>
    </Modal>
  )
}

function ArticleForm({
  article,
  categories,
  defaults,
  onDone,
  onClose,
}: DialogProps & { article?: ArticleDetail }) {
  return (
    <FormModal
      title={article ? t("编辑文章") : t("新建文章")}
      className="max-w-4xl"
      onClose={onClose}
      onSubmit={async (values) => {
        const input: ArticleInput = {
          language: values.raw("language") as Language,
          category: values.text("category"),
          title: values.text("title"),
          body: values.raw("body"),
          visible: values.checked("visible"),
        }
        if (article) await knowledgeApi.update(article.id, input)
        else await knowledgeApi.create(input)
        onDone()
      }}
    >
      <InputField
        fieldClassName="sm:col-span-2"
        label={t("标题")}
        name="title"
        maxLength={120}
        required
        defaultValue={article?.title}
      />
      <InputField
        label={t("分类")}
        name="category"
        list="knowledge-categories"
        autoComplete="off"
        maxLength={64}
        required
        defaultValue={article?.category ?? defaults.category}
      />
      <datalist id="knowledge-categories">
        {categories.map((name) => (
          <option key={name} value={name} />
        ))}
      </datalist>
      <SelectField
        label={t("语言")}
        name="language"
        defaultValue={article?.language ?? defaults.language}
      >
        {languages.map(([value, name]) => (
          <option key={value} value={value}>
            {name}
          </option>
        ))}
      </SelectField>
      <SwitchField
        fieldClassName="sm:col-span-2"
        label={t("显示")}
        name="visible"
        defaultChecked={article?.visible ?? true}
      />
      <MarkdownField
        fieldClassName="sm:col-span-2"
        label={t("内容")}
        name="body"
        required
        tools={tools}
        renderPreview={(body) => <ArticlePreview body={body} />}
        defaultValue={article?.body}
      />
    </FormModal>
  )
}

function ArticlePreview({ body }: { body: string }) {
  return AccessMarks.split(body).map((part, i) =>
    i % 2 === 0 ? (
      <Markdown key={i}>{part}</Markdown>
    ) : (
      <section
        key={i}
        aria-label={t("仅订阅有效的用户可见")}
        className="my-3 rounded-lg border border-dashed border-primary p-3"
      >
        <p className="mb-2 flex items-center gap-2 text-sm font-medium">
          <LockKeyhole className="size-4 shrink-0" />
          {t("仅订阅有效的用户可见")}
        </p>
        <Markdown>{part}</Markdown>
      </section>
    )
  )
}
