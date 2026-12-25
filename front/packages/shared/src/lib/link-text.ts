export interface TextPart {
  text: string
  // 有值时显示为链接
  href?: string
}

// 从纯文本中找出网址，其余内容原样保留
export class LinkText {
  // 域名只取 ASCII 字符，紧跟在域名后面的中文不属于网址；路径里可以有各种文字，遇到中文标点结束
  private static readonly url =
    /\bhttps?:\/\/[^\s"<>\\^`{|}/?#\u007f-\u{10ffff}]+(?:[/?#](?:[^\s"<>\\^`{|}\u007f-\u{10ffff}]|[\p{L}\p{N}\p{M}\u200c\u200d])*)?/giu

  // 去掉句末的标点；右括号只在没有对应的左括号时去掉
  private static trim(url: string): string {
    const count = (char: string) => url.split(char).length - 1
    const unpaired = {
      ")": count(")") - count("("),
      "]": count("]") - count("["),
    }
    let end = url.length
    for (; end > 0; end--) {
      const last = url[end - 1]!
      if (last === ")" || last === "]") {
        if (unpaired[last]-- <= 0) break
      } else if (!`.,;:!?'"`.includes(last)) {
        break
      }
    }
    return url.slice(0, end)
  }

  static parse(text: string): TextPart[] {
    const parts: TextPart[] = []
    let end = 0
    for (const { 0: match, index } of text.matchAll(LinkText.url)) {
      const href = LinkText.trim(match)
      if (!URL.canParse(href)) continue
      if (index > end) parts.push({ text: text.slice(end, index) })
      parts.push({ text: href, href })
      end = index + href.length
    }
    if (end < text.length) parts.push({ text: text.slice(end) })
    return parts
  }
}
