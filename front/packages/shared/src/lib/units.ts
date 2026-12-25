import { I18n, msg, t } from "./i18n"

export class Traffic {
  private static readonly GB = 1024 ** 3
  private static readonly units = [
    msg("B"),
    msg("KB"),
    msg("MB"),
    msg("GB"),
    msg("TB"),
    msg("PB"),
  ]

  static format(bytes: number): string {
    let value = bytes
    let unit = 0
    // 按保留两位小数后的结果判断进位，避免显示成 1024 MB
    while (
      unit < Traffic.units.length - 1 &&
      Number(value.toFixed(2)) >= 1024
    ) {
      value /= 1024
      unit++
    }
    const number = I18n.number(value, {
      maximumFractionDigits: 2,
      useGrouping: false,
    })
    return I18n.isolate(`${number} ${t(Traffic.units[unit]!)}`)
  }

  // 除以 2 的幂没有精度损失，未修改的额度原样换算回同一个字节数
  static toGigabytes(bytes: number): string {
    return String(bytes / Traffic.GB)
  }

  static parseGigabytes(text: string): number {
    return Math.round(Number(text) * Traffic.GB)
  }

  // 刻度间隔取 2 的幂，换算成任何单位都是整齐的数
  static axis(max: number): number[] {
    if (max <= 0) return [0]
    const step = 2 ** Math.max(0, Math.ceil(Math.log2(max / 4)))
    const count = Math.ceil(max / step)
    return Array.from({ length: count + 1 }, (_, index) => index * step)
  }
}

export class Rate {
  static format(percent: number): string {
    return I18n.isolate(
      t("{{rate}} 倍", {
        rate: I18n.number(percent / 100, { maximumFractionDigits: 2 }),
      })
    )
  }

  static toInput(percent: number): string {
    return String(percent / 100)
  }

  static parse(text: string): number {
    return Math.round(Number(text) * 100)
  }
}

export class Limit {
  static speed(mbps: number | null): string {
    return mbps === null
      ? t("不限")
      : I18n.isolate(`${I18n.number(mbps)} ${t("Mbps")}`)
  }

  static devices(count: number | null): string {
    return count === null ? t("不限") : t("{{count}} 台", { count })
  }
}
