import { I18n } from "./i18n"

// 金额一律为整数分，换算只用整数和字符串，不经过浮点数
export class Money {
  // 站点配置加载后写入，此后渲染的金额都使用它
  static symbol = "¥"
  // 输入框的 pattern。不少地区用逗号作小数点
  static readonly pattern = "\\d{1,10}([.,]\\d{1,2})?"

  static format(cents: number): string {
    // 传入字符串时 Intl 按十进制精确处理
    const amount = Money.toInput(Math.abs(cents)) as `${number}`
    const text = new Intl.NumberFormat(I18n.language, {
      minimumFractionDigits: 2,
    }).format(amount)
    return I18n.isolate(`${cents < 0 ? "-" : ""}${Money.symbol}${text}`)
  }

  static toInput(cents: number): string {
    const digits = String(Math.abs(cents)).padStart(3, "0")
    const text = `${digits.slice(0, -2)}.${digits.slice(-2)}`
    return cents < 0 ? `-${text}` : text
  }

  // 空文本返回 null，表示没有填写
  static parse(text: string): number | null {
    if (text === "") return null
    if (!new RegExp(`^${Money.pattern}$`).test(text)) {
      throw new RangeError(`无效的金额：${text}`) // i18n-ignore
    }
    const [yuan = "", fraction = ""] = text.split(/[.,]/)
    return Number(yuan + fraction.padEnd(2, "0"))
  }

  // 图表刻度
  static axis(max: number): number[] {
    return Axis.decimal(max, 100)
  }
}

export class Axis {
  // 间隔为 1、2、5 乘以 10 的幂，且不小于 min
  static decimal(max: number, min = 1): number[] {
    if (max <= 0) return [0]
    const rough = max / 4
    const power = 10 ** Math.floor(Math.log10(rough))
    const step = Math.max(
      min,
      [1, 2, 5, 10].map((n) => n * power).find((n) => n >= rough)!
    )
    const count = Math.ceil(max / step)
    return Array.from({ length: count + 1 }, (_, index) => index * step)
  }
}
