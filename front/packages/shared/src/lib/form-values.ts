import { DateTime } from "./date-time"
import { Money } from "./money"
import { Traffic } from "./units"

export class FormValues {
  private readonly data: FormData

  constructor(form: HTMLFormElement | FormData) {
    this.data = form instanceof FormData ? form : new FormData(form)
  }

  // 原样返回，用于密码
  raw(name: string): string {
    return String(this.data.get(name) ?? "")
  }

  text(name: string): string {
    return this.raw(name).trim()
  }

  number(name: string): number {
    return Number(this.text(name))
  }

  // 留空表示不限
  optionalNumber(name: string): number | null {
    return this.text(name) === "" ? null : this.number(name)
  }

  gigabytes(name: string): number {
    return Traffic.parseGigabytes(this.text(name))
  }

  // MoneyField 的值，单位为分，留空返回 null
  cents(name: string): number | null {
    return Money.parse(this.text(name))
  }

  // DateTimeField 的值，传入原值以保留秒
  dateTime(name: string, original: string | null = null): string | null {
    return DateTime.fromInput(this.text(name), original)
  }

  // TagsField、MultiSelectField 等同名多值字段
  list(name: string): string[] {
    return this.data.getAll(name).map(String)
  }

  checked(name: string): boolean {
    return this.data.has(name)
  }

  lines(name: string): string[] {
    return FormValues.splitLines(this.raw(name))
  }

  // 全部控件的当前内容，用于判断是否修改过。不依赖 name，受控的输入框也包含在内
  static snapshot(form: HTMLFormElement): string {
    return JSON.stringify(
      Array.from(form.elements, (element) =>
        element instanceof HTMLInputElement &&
        ["checkbox", "radio"].includes(element.type)
          ? element.checked
          : (element as HTMLInputElement).value
      )
    )
  }

  static splitLines(text: string): string[] {
    return text
      .split("\n")
      .map((line) => line.trim())
      .filter((line) => line !== "")
  }
}
