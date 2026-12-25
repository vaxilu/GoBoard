import { ChevronDown, Eye, EyeOff } from "lucide-react"
import {
  useEffect,
  useEffectEvent,
  useId,
  useState,
  type ComponentProps,
  type ReactNode,
} from "react"
import { cn } from "cn"

import { DateTime } from "../lib/date-time"
import { t } from "../lib/i18n"
import { Money } from "../lib/money"
import { Button } from "./button"
import { Input } from "./input"
import { Label } from "./label"

function Field({
  id,
  label,
  className,
  children,
}: {
  id: string
  label: string
  className?: string
  children: ReactNode
}) {
  return (
    <div className={cn("grid min-w-0 content-start gap-2", className)}>
      <Label htmlFor={id}>{label}</Label>
      {children}
    </div>
  )
}

export const controlClass =
  "w-full min-w-0 rounded-lg border border-input bg-popover px-3 text-base transition-colors outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/60 disabled:opacity-50 compact:text-sm"

type FieldProps = { label: string; fieldClassName?: string }

export function InputField({
  label,
  fieldClassName,
  suffix,
  error,
  className,
  ...props
}: ComponentProps<"input"> &
  FieldProps & {
    suffix?: string
    // 只属于这个字段的错误，显示在输入框下方
    error?: string
  }) {
  const id = useId()
  return (
    <Field id={id} label={label} className={fieldClassName}>
      <div className="relative">
        <Input
          id={id}
          className={cn(suffix && "pe-14", className)}
          aria-describedby={error ? `${id}-error` : suffix && `${id}-suffix`}
          aria-invalid={error ? true : undefined}
          {...props}
        />
        {suffix && (
          <span
            id={`${id}-suffix`}
            className="pointer-events-none absolute inset-y-0 end-3 flex items-center text-sm text-muted-foreground"
          >
            {suffix}
          </span>
        )}
      </div>
      {error && (
        <p
          id={`${id}-error`}
          role="alert"
          className="text-sm wrap-anywhere text-destructive"
        >
          {error}
        </p>
      )}
    </Field>
  )
}

export function SelectField({
  label,
  fieldClassName,
  className,
  ...props
}: ComponentProps<"select"> & FieldProps) {
  const id = useId()
  return (
    <Field id={id} label={label} className={fieldClassName}>
      <div className="relative">
        <select
          id={id}
          className={cn(
            controlClass,
            "h-11 appearance-none truncate pe-9 compact:h-9",
            className
          )}
          {...props}
        />
        <ChevronDown
          aria-hidden
          className="pointer-events-none absolute end-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
        />
      </div>
    </Field>
  )
}

export function TextareaField({
  label,
  fieldClassName,
  className,
  ...props
}: ComponentProps<"textarea"> & FieldProps) {
  const id = useId()
  return (
    <Field id={id} label={label} className={fieldClassName}>
      <textarea
        id={id}
        rows={3}
        spellCheck={false}
        className={cn(controlClass, "py-2 wrap-anywhere", className)}
        {...props}
      />
    </Field>
  )
}

// 密钥类内容，默认遮挡
export function SecretField({
  label,
  fieldClassName,
  className,
  ...props
}: Omit<ComponentProps<"input">, "type"> & FieldProps) {
  const id = useId()
  const [visible, setVisible] = useState(false)
  return (
    <Field id={id} label={label} className={fieldClassName}>
      <div className="relative">
        <Input
          id={id}
          type={visible ? "text" : "password"}
          autoComplete="new-password"
          spellCheck={false}
          className={cn("pe-12 font-mono", className)}
          {...props}
        />
        <Button
          variant="ghost"
          size="icon"
          className="absolute end-0 top-0"
          aria-label={
            visible
              ? t("隐藏{{label}}", { label })
              : t("显示{{label}}", { label })
          }
          onClick={() => setVisible(!visible)}
        >
          {visible ? <EyeOff /> : <Eye />}
        </Button>
      </div>
    </Field>
  )
}

const SECRET_MASK = "********"

// 开始修改遮盖值时先整体清空，只留下新输入的内容，避免把星号当作密钥保存。
// 回车提交和撤销也会触发 beforeinput，它们不修改遮盖值
function clearMask({ target, inputType }: InputEvent) {
  const input = target as HTMLInputElement
  if (input.value !== SECRET_MASK) return
  if (/^(insertLineBreak|history)/.test(inputType)) return
  input.value = ""
}

// 接口不返回的密钥，已设置时显示为遮盖值。原样提交表示不修改，清空表示删除
export function MaskedSecretField(
  props: Omit<ComponentProps<typeof SecretField>, "ref" | "onFocus" | "onInput">
) {
  return (
    <SecretField
      onFocus={(event) => event.target.select()}
      // React 的 onBeforeInput 不包含删除，需要监听原生事件
      ref={(input) => input?.addEventListener("beforeinput", clearMask)}
      {...props}
    />
  )
}

export function CheckboxField({
  label,
  fieldClassName,
  className,
  ...props
}: Omit<ComponentProps<"input">, "type"> & FieldProps) {
  return (
    <label
      className={cn(
        "flex min-h-11 min-w-0 cursor-pointer items-center gap-3 text-sm font-medium compact:min-h-9",
        // 列表里的开关没有文字，触屏上仍要有足够的点击宽度
        !label && "min-w-11 in-[dd]:justify-end",
        fieldClassName
      )}
    >
      <input
        type="checkbox"
        className={cn("size-5 shrink-0 accent-primary", className)}
        {...props}
      />
      {label && <span className="min-w-0 wrap-anywhere">{label}</span>}
    </label>
  )
}

// 开关，取值方式与 CheckboxField 相同
export function SwitchField({
  className,
  ...props
}: ComponentProps<typeof CheckboxField>) {
  return (
    <CheckboxField
      role="switch"
      className={cn(
        "h-5 w-9 appearance-none rounded-full bg-input transition-colors outline-none before:m-0.5 before:block before:size-4 before:rounded-full before:bg-background before:transition-transform checked:bg-primary checked:before:translate-x-4 focus-visible:ring-3 focus-visible:ring-ring/60 disabled:opacity-50 rtl:checked:before:-translate-x-4",
        className
      )}
      {...props}
    />
  )
}

// 金额输入，单位为元。用 values.cents(name) 读取整数分
export function MoneyField({
  defaultCents,
  ...props
}: Omit<ComponentProps<typeof InputField>, "type" | "defaultValue"> & {
  defaultCents?: number | null
}) {
  return (
    <InputField
      inputMode="decimal"
      autoComplete="off"
      pattern={Money.pattern}
      suffix={Money.symbol}
      title={t("请输入金额，最多两位小数")}
      defaultValue={defaultCents == null ? "" : Money.toInput(defaultCents)}
      {...props}
    />
  )
}

// 用 values.dateTime(name, 原值) 读取
export function DateTimeField({
  defaultIso = null,
  className,
  ...props
}: Omit<ComponentProps<typeof InputField>, "type" | "defaultValue"> & {
  defaultIso?: string | null
}) {
  return (
    <InputField
      type="datetime-local"
      className={cn("appearance-none", className)}
      defaultValue={DateTime.toInput(defaultIso)}
      {...props}
    />
  )
}

// 日期，形如 2026-01-31，用于筛选。只在日期完整且在范围内时通知，清空时为空串；
// 超出范围时在离开输入框后提示，范围放宽到包含它时再通知
export function DateField({
  value,
  min = "2000-01-01",
  max,
  onChange,
  onBlur,
  ...props
}: Omit<
  ComponentProps<typeof InputField>,
  "type" | "value" | "min" | "max" | "onChange" | "className"
> & {
  value: string
  min?: string
  max?: string
  onChange: (day: string) => void
}) {
  // 键盘逐段输入时会经过无效的日期，需要保留在输入框里
  const [text, setText] = useState(value)
  const [applied, setApplied] = useState(value)
  if (value !== applied) {
    setApplied(value)
    setText(value)
  }

  const [touched, setTouched] = useState(false)
  const early = text !== "" && text < min
  const late = text !== "" && !!max && text > max
  const day = (date: string) => ({ date: DateTime.formatDay(date) })

  const applyPending = useEffectEvent(() => {
    if (touched && text !== value && !early && !late) onChange(text)
  })
  useEffect(() => applyPending(), [min, max])

  return (
    <InputField
      type="date"
      className="appearance-none"
      min={min}
      max={max}
      error={
        // 正在输入时不提示；没有修改、但因范围变化而失效的日期立即提示
        !touched && text !== value
          ? undefined
          : early
            ? t("不能早于 {{date}}", day(min))
            : late
              ? t("不能晚于 {{date}}", day(max!))
              : undefined
      }
      // 最窄的手机放不下两个并排的日期
      fieldClassName="max-[22rem]:col-span-full"
      value={text}
      onChange={({ target }) => {
        setText(target.value)
        setTouched(false)
        if (target.validity.valid) onChange(target.value)
      }}
      onBlur={(event) => {
        setTouched(true)
        onBlur?.(event)
      }}
      {...props}
    />
  )
}

// 从已有选项中多选。用 values.list(name) 读取
export function MultiSelectField({
  label,
  name,
  options,
  defaultValues = [],
  fieldClassName,
}: FieldProps & {
  name: string
  options: { value: string | number; label: string }[]
  defaultValues?: (string | number)[]
}) {
  return (
    <fieldset className={cn("min-w-0", fieldClassName)}>
      <legend className="mb-2 text-sm leading-none font-medium">{label}</legend>
      <div className="grid max-h-56 overflow-y-auto overscroll-contain rounded-lg border border-input px-3">
        {options.length === 0 && (
          <p className="py-3 text-sm text-muted-foreground">{t("暂无选项")}</p>
        )}
        {options.map((option) => (
          <CheckboxField
            key={option.value}
            label={option.label}
            name={name}
            value={option.value}
            defaultChecked={defaultValues.includes(option.value)}
          />
        ))}
      </div>
    </fieldset>
  )
}

export function FormError({ children }: { children?: string }) {
  return (
    children && (
      <p role="alert" className="text-sm wrap-anywhere text-destructive">
        {children}
      </p>
    )
  )
}
