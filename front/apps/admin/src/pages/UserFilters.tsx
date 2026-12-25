import { Button } from "@goboard/shared/components/button"
import { FormModal } from "@goboard/shared/components/dialog"
import {
  InputField,
  MoneyField,
  SelectField,
} from "@goboard/shared/components/fields"
import { ListFilters } from "@goboard/shared/components/list-filters"
import { SearchForm } from "@goboard/shared/components/search-form"
import { statuses } from "@goboard/shared/components/status-badge"
import { t } from "@goboard/shared/lib/i18n"
import { ListFilter, Plus, Trash2, X } from "lucide-react"
import { useRef, useState } from "react"
import { flushSync } from "react-dom"

import type { ConditionOp, UserFilter } from "../api/users"
import {
  ConditionField,
  UserConditions,
  type ConditionOptions,
} from "../user-conditions"

// 常用条件直接修改，高级条件在弹窗里编辑。onChange 的键为地址栏参数名
export function UserFilters({
  filter,
  options,
  onChange,
}: {
  filter: UserFilter
  options: ConditionOptions
  onChange: (values: Record<string, string>) => void
}) {
  const [editing, setEditing] = useState(false)
  const { conditions, match } = filter
  const setConditions = (next: UserFilter["conditions"]) =>
    onChange({
      conditions: UserConditions.stringify(next),
      match: next.length > 0 && match === "any" ? match : "",
    })

  return (
    <div className="mb-4 grid gap-3">
      <ListFilters
        className="mb-0 items-end lg:grid-cols-[minmax(0,24rem)_11rem_11rem_auto] lg:justify-start"
        count={
          [filter.status, filter.plan_id].filter(Boolean).length +
          conditions.length
        }
        search={
          <SearchForm
            label={t("邮箱")}
            inputMode="email"
            value={filter.q}
            onSearch={(q) => onChange({ q })}
          />
        }
      >
        <SelectField
          label={t("状态")}
          value={filter.status}
          onChange={({ target }) => onChange({ status: target.value })}
        >
          <option value="">{t("全部")}</option>
          {Object.entries(statuses).map(([value, { label }]) => (
            <option key={value} value={value}>
              {t(label)}
            </option>
          ))}
        </SelectField>
        <SelectField
          label={t("套餐", { context: "item" })}
          value={filter.plan_id ?? ""}
          onChange={({ target }) => onChange({ plan_id: target.value })}
        >
          <option value="">{t("全部")}</option>
          {options.plans.map((plan) => (
            <option key={plan.id} value={plan.id}>
              {plan.name}
            </option>
          ))}
        </SelectField>
        <Button
          variant="outline"
          className="max-lg:col-span-2"
          onClick={() => setEditing(true)}
        >
          <ListFilter />
          {t("高级筛选")}
        </Button>
      </ListFilters>
      {conditions.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 text-sm">
          {conditions.length > 1 && (
            <span className="text-muted-foreground">
              {match === "any" ? t("满足任一条件") : t("满足全部条件")}
            </span>
          )}
          <ul aria-label={t("高级筛选")} className="contents">
            {conditions.map((condition, index) => {
              const text = UserConditions.field(condition.field)!.describe(
                condition,
                options
              )
              return (
                <li key={index} className="max-w-full">
                  <Button
                    size="sm"
                    variant="secondary"
                    className="h-auto min-h-11 max-w-full py-1 whitespace-normal compact:h-auto compact:min-h-8"
                    aria-label={t("移除条件 {{name}}", { name: text })}
                    onClick={() =>
                      setConditions(conditions.filter((_, i) => i !== index))
                    }
                  >
                    <bdi className="line-clamp-2 min-w-0 text-start wrap-anywhere">
                      {text}
                    </bdi>
                    <X />
                  </Button>
                </li>
              )
            })}
          </ul>
          <Button size="sm" variant="ghost" onClick={() => setConditions([])}>
            {t("清除条件")}
          </Button>
        </div>
      )}
      {editing && (
        <ConditionsModal
          filter={filter}
          options={options}
          onApply={(values) => {
            onChange(values)
            setEditing(false)
          }}
          onClose={() => setEditing(false)}
        />
      )}
    </div>
  )
}

// text 为输入框里的内容，提交时换算为接口所需的类型
interface Draft {
  id: number
  field: ConditionField
  op: ConditionOp
  text: string
}

function ConditionsModal({
  filter,
  options,
  onApply,
  onClose,
}: {
  filter: UserFilter
  options: ConditionOptions
  onApply: (values: Record<string, string>) => void
  onClose: () => void
}) {
  const [nextId, setNextId] = useState(UserConditions.max)
  const [drafts, setDrafts] = useState<Draft[]>(() =>
    filter.conditions.length > 0
      ? filter.conditions.map(({ field: key, op, value }, id) => {
          const field = UserConditions.field(key)!
          return { id, field, op, text: field.toInput(op, value) }
        })
      : [blank(0)]
  )

  function blank(id: number, field = UserConditions.fields[0]): Draft {
    return {
      id,
      field,
      op: field.ops[0]!,
      text: field.options(options)?.[0]?.value ?? "",
    }
  }

  const addButton = useRef<HTMLButtonElement>(null)

  // 焦点移到相邻的条件，没有时移到“添加条件”
  function remove(index: number, form: HTMLFormElement) {
    flushSync(() => setDrafts(drafts.filter((_, i) => i !== index)))
    const rest = form.querySelectorAll("fieldset")
    const next = rest[index] ?? rest[index - 1]
    const target = next?.querySelector("select") ?? addButton.current
    target?.focus()
  }

  const replace = (draft: Draft) =>
    setDrafts(drafts.map((item) => (item.id === draft.id ? draft : item)))

  return (
    <FormModal
      title={t("高级筛选")}
      submitLabel={t("应用筛选")}
      className="max-w-3xl"
      onClose={onClose}
      onSubmit={async (values) =>
        onApply({
          match: drafts.length > 1 ? values.text("match") : "",
          conditions: UserConditions.stringify(
            drafts.map(({ field, op, text }) => ({
              field: field.key,
              op,
              value: ConditionField.hasValue(op)
                ? field.parse(op, text)
                : undefined,
            }))
          ),
        })
      }
    >
      {drafts.length > 1 && (
        <SelectField
          label={t("条件关系")}
          name="match"
          defaultValue={filter.match}
          fieldClassName="sm:col-span-2 sm:max-w-60"
        >
          <option value="all">{t("满足全部条件")}</option>
          <option value="any">{t("满足任一条件")}</option>
        </SelectField>
      )}
      {drafts.map((draft, index) => (
        <fieldset
          key={draft.id}
          className="grid min-w-0 grid-cols-2 items-end gap-3 rounded-lg border p-3 sm:col-span-2 sm:grid-cols-[1fr_9rem_1.2fr_auto]"
        >
          <legend className="sr-only">
            {t("条件 {{number}}", { number: index + 1 })}
          </legend>
          <SelectField
            label={t("字段")}
            autoFocus={draft.id >= UserConditions.max}
            value={draft.field.key}
            onChange={({ target }) =>
              replace(blank(draft.id, UserConditions.field(target.value)))
            }
          >
            {UserConditions.fields.map(({ key, label }) => (
              <option key={key} value={key}>
                {t(label)}
              </option>
            ))}
          </SelectField>
          <SelectField
            label={t("比较方式")}
            value={draft.op}
            onChange={({ target }) => {
              const op = target.value as ConditionOp
              // “在当天”只取日期，与其他时间条件的输入格式不同
              const reset = (draft.op === "on_day") !== (op === "on_day")
              replace({ ...draft, op, text: reset ? "" : draft.text })
            }}
          >
            {draft.field.ops.map((op) => (
              <option key={op} value={op}>
                {draft.field.opLabel(op)}
              </option>
            ))}
          </SelectField>
          <div className="flex items-end gap-2 max-sm:col-span-2 sm:col-span-2">
            <div className="min-w-0 flex-1">
              {ConditionField.hasValue(draft.op) && (
                <ValueField
                  draft={draft}
                  options={options}
                  onChange={(text) => replace({ ...draft, text })}
                />
              )}
            </div>
            <Button
              variant="ghost"
              size="icon"
              aria-label={t("删除条件 {{number}}", { number: index + 1 })}
              onClick={({ currentTarget }) =>
                remove(index, currentTarget.form!)
              }
            >
              <Trash2 />
            </Button>
          </div>
        </fieldset>
      ))}
      {drafts.length < UserConditions.max && (
        <Button
          ref={addButton}
          variant="outline"
          className="justify-self-start sm:col-span-2"
          onClick={() => {
            setDrafts([...drafts, blank(nextId)])
            setNextId(nextId + 1)
          }}
        >
          <Plus />
          {t("添加条件")}
        </Button>
      )}
    </FormModal>
  )
}

function ValueField({
  draft: { field, op, text },
  options,
  onChange,
}: {
  draft: Draft
  options: ConditionOptions
  onChange: (text: string) => void
}) {
  const choices = field.options(options)
  const props = {
    label: t("值"),
    value: text,
    onChange: ({ target }: { target: { value: string } }) =>
      onChange(target.value),
    required: true,
  }
  if (choices) {
    return (
      <SelectField {...props}>
        {choices.map(({ value, label }) => (
          <option key={value} value={value}>
            {label}
          </option>
        ))}
      </SelectField>
    )
  }
  switch (field.kind) {
    case "money":
      return <MoneyField {...props} />
    case "traffic":
      return (
        <InputField
          {...props}
          type="number"
          inputMode="decimal"
          min={0}
          step="any"
          suffix={t("GB")}
        />
      )
    case "integer":
    case "reference":
      return (
        <InputField
          {...props}
          type="number"
          inputMode="numeric"
          min={0}
          max={Number.MAX_SAFE_INTEGER}
        />
      )
    case "time":
      return (
        <InputField
          {...props}
          key={op === "on_day" ? "date" : "time"}
          type={op === "on_day" ? "date" : "datetime-local"}
          min={op === "on_day" ? "1970-01-02" : "1970-01-02T00:00"}
          max={op === "on_day" ? "9998-12-30" : "9998-12-30T00:00"}
          className="appearance-none"
        />
      )
    case "text":
    case "secret":
      return (
        <InputField
          {...props}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          maxLength={500}
        />
      )
    // 这些字段从选项中选择
    case "boolean":
    case "online":
    case "status":
    case "plan":
    case "group":
      return null
    default:
      return field.kind satisfies never
  }
}
