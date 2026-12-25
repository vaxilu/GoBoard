import { Button } from "@goboard/shared/components/button"
import { Card, CardContent } from "@goboard/shared/components/card"
import { ConfirmDialog } from "@goboard/shared/components/dialog"
import { FormError, InputField } from "@goboard/shared/components/fields"
import { Toast } from "@goboard/shared/components/toast"
import { useAction } from "@goboard/shared/hooks/use-action"
import { useFormLock } from "@goboard/shared/hooks/use-form-lock"
import { FormValues } from "@goboard/shared/lib/form-values"
import { t } from "@goboard/shared/lib/i18n"
import {
  Fragment,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ComponentProps,
  type FormEvent,
  type ReactNode,
} from "react"

import {
  settingsApi,
  type Settings,
  type SettingsGroup,
} from "../../api/settings"
import { UnsavedGuard } from "../../UnsavedGuard"

// 每个标签页组件的参数，原样传给 SettingsForm
export interface GroupProps<Group extends SettingsGroup> {
  group: Group
  settings: Settings[Group]
  onSaved: (group: Group, settings: Settings[Group]) => void
}

type KeysOf<T, Value> = {
  [K in keyof T]: T[K] extends Value ? K & string : never
}[keyof T]

// 不能按现有值的类型读取的字段
type Readers<T> = { [K in keyof T]?: (values: FormValues) => T[K] }

// 生成字段组件的 name 与默认值，字段名由类型检查
class Fields<T> {
  readonly settings: T

  constructor(settings: T) {
    this.settings = settings
  }

  value<K extends KeysOf<T, string | number>>(name: K) {
    return { name, defaultValue: this.settings[name] as string | number }
  }

  checked<K extends KeysOf<T, boolean>>(name: K) {
    return { name, defaultChecked: this.settings[name] as boolean }
  }

  list<K extends KeysOf<T, string[]>>(name: K) {
    return { name, defaultValues: this.settings[name] as string[] }
  }

  // 只读取表单中存在的字段，没有显示的字段不提交，保持原值
  read(form: HTMLFormElement, readers: Readers<T>): Partial<T> {
    const values = new FormValues(form)
    const result: Partial<T> = {}
    for (const name in this.settings) {
      const element = form.elements.namedItem(name)
      if (!element) continue
      const reader = readers[name]
      const current = this.settings[name]
      result[name] = reader
        ? reader(values)
        : ((typeof current === "boolean"
            ? values.checked(name)
            : typeof current === "number"
              ? values.number(name)
              : !Array.isArray(current)
                ? values.text(name)
                : element instanceof HTMLTextAreaElement
                  ? values.lines(name)
                  : values.list(name)) as T[typeof name])
    }
    return result
  }
}

// 一组设置的表单。children 的 draft 随开关和下拉框变化，用于按需显示关联字段
export function SettingsForm<Group extends SettingsGroup>({
  group,
  settings,
  onSaved,
  readers = {},
  confirm,
  children,
}: GroupProps<Group> & {
  readers?: Readers<Settings[Group]>
  // 返回后果说明时，保存前需要用户确认
  confirm?: (input: Partial<Settings[Group]>) => string | undefined
  children: (
    fields: Fields<Settings[Group]>,
    draft: Settings[Group],
    isDirty: () => boolean
  ) => ReactNode
}) {
  const { pending, error, run } = useAction()
  const fields = new Fields(settings)
  const [draft, setDraft] = useState(settings)
  // 每次保存后加一，用保存后的值重建全部字段
  const [version, setVersion] = useState(0)
  const [confirming, setConfirming] = useState<{
    input: Partial<Settings[Group]>
    description: string
  }>()
  const form = useRef<HTMLFormElement>(null)
  const submit = useRef<HTMLButtonElement>(null)
  const submitted = useRef(false)
  const original = useRef("")

  // 保存后会用新的值重建字段，期间的修改会丢失
  useFormLock(form, pending)

  const isDirty = () => FormValues.snapshot(form.current!) !== original.current

  useLayoutEffect(() => {
    original.current = FormValues.snapshot(form.current!)
  }, [version])

  // 重建字段后焦点会丢失
  useEffect(() => {
    if (pending || !submitted.current) return
    submitted.current = false
    if (document.activeElement === document.body) submit.current?.focus()
  }, [pending])

  function handleChange({ target, currentTarget }: FormEvent<HTMLFormElement>) {
    if (!(target instanceof Element)) return
    if (!target.matches("select, [type=checkbox]")) return
    const values = new FormValues(currentTarget)
    const name = (target as HTMLInputElement).name as KeysOf<
      Settings[Group],
      unknown
    >
    setDraft({
      ...draft,
      [name]: target.matches("select")
        ? values.text(name)
        : values.checked(name),
    })
  }

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const input = fields.read(event.currentTarget, readers)
    const description = confirm?.(input)
    if (description) setConfirming({ input, description })
    else {
      submitted.current = true
      void run(() => save(input))
    }
  }

  async function save(input: Partial<Settings[Group]>) {
    const saved = await settingsApi.save(group, input)
    onSaved(group, saved)
    setDraft(saved)
    setVersion(version + 1)
    Toast.success(t("已保存"))
  }

  return (
    <Card className="max-w-3xl overflow-clip">
      <CardContent>
        <form
          ref={form}
          className="grid gap-6"
          onSubmit={handleSubmit}
          onChange={handleChange}
        >
          <Fragment key={version}>{children(fields, draft, isDirty)}</Fragment>
          <div className="flex flex-wrap items-center gap-3 sheet:sticky sheet:bottom-0 sheet:z-1 sheet:-mx-(--card-spacing) sheet:-mb-(--card-spacing) sheet:border-t sheet:bg-card sheet:p-(--card-spacing) sheet:pb-[max(var(--card-spacing),env(safe-area-inset-bottom))]">
            <Button
              ref={submit}
              type="submit"
              focusableWhenDisabled
              disabled={pending}
              className="max-sm:w-full"
            >
              {pending ? t("提交中…") : t("保存")}
            </Button>
            <FormError>{error}</FormError>
          </div>
        </form>
      </CardContent>
      <UnsavedGuard isDirty={isDirty} />
      {confirming && (
        <ConfirmDialog
          title={t("保存修改？")}
          description={confirming.description}
          confirmLabel={t("保存")}
          onClose={() => setConfirming(undefined)}
          onConfirm={async () => {
            await save(confirming.input)
            setConfirming(undefined)
          }}
        />
      )}
    </Card>
  )
}

export function Section({
  title,
  children,
}: {
  title: string
  children: ReactNode
}) {
  return (
    <section className="grid gap-4 not-first:border-t not-first:pt-6 sm:grid-cols-2">
      <h2 className="font-medium sm:col-span-2">{title}</h2>
      {children}
    </section>
  )
}

export function NumberField(props: ComponentProps<typeof InputField>) {
  return <InputField type="number" inputMode="numeric" required {...props} />
}
