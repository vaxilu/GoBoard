import i18next, { type FormatterModule } from "i18next"
import { initReactI18next } from "react-i18next"

export type Language =
  "zh-CN" | "zh-TW" | "en-US" | "ja-JP" | "ko-KR" | "vi-VN" | "ru-RU" | "fa-IR"

// 语言以自己的文字显示，不随界面语言变化
export const languageNames: Record<Language, string> = {
  "zh-CN": "简体中文", // i18n-ignore
  "zh-TW": "繁體中文", // i18n-ignore
  "en-US": "English",
  "ja-JP": "日本語", // i18n-ignore
  "ko-KR": "한국어",
  "vi-VN": "Tiếng Việt",
  "ru-RU": "Русский",
  "fa-IR": "فارسی",
}

export type Messages = Record<string, string>

// 翻译界面文字，key 为中文原文，没有翻译时显示原文。
// 不使用 hook，组件和普通函数都可以调用；切换语言时由根组件触发整棵树重新渲染
export function t(
  key: string,
  params?: Record<string, string | number>
): string {
  return i18next.t(key, params ?? {})
}

// 标记模块级常量里的文字，供检查脚本收集；渲染时仍需调用 t()
export function msg(key: string): string {
  return key
}

export class I18n {
  // 原文所用的语言，不需要翻译文件
  static readonly source: Language = "zh-CN"
  private static readonly storageKey = "goboard.language"
  private static readonly numberFormats = new Map<string, Intl.NumberFormat>()

  static languages: Language[] = [I18n.source]
  private static load: (language: Language) => Promise<Messages>
  // 最近一次选择的语言，加载较慢的旧选择不再生效
  private static wanted: Language

  static get language(): Language {
    return i18next.language as Language
  }

  // 首次渲染前调用。翻译文件加载失败时以原文显示，不阻塞页面
  static async start(
    languages: Language[],
    load: (language: Language) => Promise<Messages>
  ): Promise<void> {
    I18n.languages = languages
    I18n.load = load
    const saved = localStorage.getItem(I18n.storageKey)
    try {
      await I18n.apply(
        languages.find((language) => language === saved) ??
          I18n.match(navigator.languages, languages)
      )
    } catch {
      await I18n.apply(I18n.source)
    }
  }

  static async change(language: Language): Promise<void> {
    if (await I18n.apply(language)) {
      localStorage.setItem(I18n.storageKey, language)
    }
  }

  // 按语言和文字匹配，zh-HK 匹配 zh-TW，en-GB 匹配 en-US。都不支持时用英语
  static match(preferred: readonly string[], languages: Language[]): Language {
    const script = (tag: string) => {
      const locale = new Intl.Locale(tag).maximize()
      return `${locale.language}-${locale.script}`
    }
    for (const tag of preferred) {
      const exact = languages.find((language) => language === tag)
      const found =
        exact ?? languages.find((language) => script(language) === script(tag))
      if (found) return found
    }
    return languages.includes("en-US") ? "en-US" : I18n.source
  }

  static number(value: number, options: Intl.NumberFormatOptions = {}): string {
    const key = I18n.language + JSON.stringify(options)
    let format = I18n.numberFormats.get(key)
    if (!format) {
      format = new Intl.NumberFormat(I18n.language, options)
      I18n.numberFormats.set(key, format)
    }
    return format.format(value)
  }

  static percent(ratio: number, digits = 0): string {
    return I18n.number(ratio, {
      style: "percent",
      maximumFractionDigits: digits,
    })
  }

  // 从右到左的语言里，“1.5 GB / 2 GB”这类数字与拉丁字母混排的内容需要隔离，否则顺序会错乱
  static isolate(text: string): string {
    return i18next.dir() === "rtl" ? `\u2068${text}\u2069` : text
  }

  // 返回是否生效，加载期间又选了其他语言时为 false
  private static async apply(language: Language): Promise<boolean> {
    I18n.wanted = language
    if (
      language !== I18n.source &&
      !i18next.hasResourceBundle(language, "translation")
    ) {
      try {
        const messages = await I18n.load(language)
        i18next.addResourceBundle(language, "translation", messages)
      } catch (error) {
        if (I18n.wanted !== language) return false
        throw error
      }
    }
    if (I18n.wanted !== language) return false
    await i18next.changeLanguage(language)
    document.documentElement.lang = language
    document.documentElement.dir = i18next.dir(language)
    return true
  }
}

// 插入文字的数字按当前语言显示
const formatter: FormatterModule = {
  type: "formatter",
  init() {},
  add() {},
  addCached() {},
  format: (value) => (typeof value === "number" ? I18n.number(value) : value),
}

void i18next
  .use(formatter)
  .use(initReactI18next)
  .init({
    lng: I18n.source,
    fallbackLng: false,
    keySeparator: false,
    nsSeparator: false,
    returnEmptyString: false,
    resources: {},
    interpolation: { escapeValue: false, alwaysFormat: true },
    react: { useSuspense: false },
  })
