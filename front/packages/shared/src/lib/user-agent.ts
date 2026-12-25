export class UserAgent {
  // 按顺序匹配：排在前面的浏览器也会带上后面的标识
  private static readonly browsers: [RegExp, string][] = [
    [/MicroMessenger/, "WeChat"],
    [/Edg(e|A|iOS)?\//, "Edge"],
    [/OPR\//, "Opera"],
    [/SamsungBrowser/, "Samsung Internet"],
    [/Firefox|FxiOS/, "Firefox"],
    [/Chrome|CriOS/, "Chrome"],
    [/Safari/, "Safari"],
  ]

  private static readonly systems: [RegExp, string][] = [
    [/iPhone/, "iPhone"],
    [/iPad/, "iPad"],
    [/Android/, "Android"],
    [/Windows/, "Windows"],
    [/Macintosh/, "macOS"],
    [/CrOS/, "ChromeOS"],
    [/Linux/, "Linux"],
  ]

  // 形如“Chrome · Windows”，无法识别时返回原文
  static describe(text: string): string {
    const find = (rules: [RegExp, string][]) =>
      rules.find(([pattern]) => pattern.test(text))?.[1]
    const parts = [find(UserAgent.browsers), find(UserAgent.systems)]
    return parts.filter((part) => part !== undefined).join(" · ") || text
  }
}
