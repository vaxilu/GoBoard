import createDOMPurify from "dompurify"
import { marked } from "marked"

import { t } from "./i18n"

// 只允许排版用的标签和属性。class、id、style 可以伪装或覆盖界面，不允许
const tags =
  "a abbr b blockquote br code dd del details div dl dt em h1 h2 h3 h4 h5 h6 hr i img input ins kbd li mark ol p pre q s small span strong sub summary sup table tbody td tfoot th thead tr u ul"
const attributes = "width height align colspan rowspan open start type checked"

// 网页、邮箱、Telegram，以及代理客户端的一键导入链接
const schemes =
  "https? mailto tel tg clash clash-verge clashmeta egern flclash happ hiddify karing loon quantumult-x shadowrocket sing-box stash streisand surfboard surge v2box v2rayng v2raytun"
// 没有协议的站内链接：第一个 / ? # 之前不能有冒号，也不能以两个斜杠开头
const links = new RegExp(
  `^(?:(?:${schemes.replaceAll(" ", "|")}):|(?![/\\\\]{2})[^:/?#]*(?:[/?#]|$))`,
  "i"
)

export class SafeHtml {
  private static readonly purify = SafeHtml.createPurify()

  static fromMarkdown(source: string): DocumentFragment {
    try {
      const html = marked.parse(source, {
        async: false,
        gfm: true,
        breaks: true,
      })
      const safe = SafeHtml.purify.sanitize(html, {
        ALLOWED_TAGS: tags.split(" "),
        ALLOWED_ATTR: [...attributes.split(" "), "href", "src", "alt", "title"],
        // 这些属性不是网址，不按 ALLOWED_URI_REGEXP 检查
        ADD_URI_SAFE_ATTR: attributes.split(" "),
        ALLOW_DATA_ATTR: false,
        ALLOW_ARIA_ATTR: false,
        ALLOWED_URI_REGEXP: links,
        RETURN_DOM_FRAGMENT: true,
      })
      if (!safe) return document.createDocumentFragment()
      SafeHtml.linkHeadings(safe)
      return safe
    } catch {
      // 嵌套几千层的引用或列表会使解析器栈溢出，按原文显示
      const pre = document.createElement("pre")
      pre.textContent = source
      const plain = document.createDocumentFragment()
      plain.append(pre)
      return plain
    }
  }

  // 标题的 id 与指向它的链接都加前缀，避免与页面自身的 id 冲突
  private static linkHeadings(content: DocumentFragment): void {
    const used = new Map<string, number>()
    for (const heading of content.querySelectorAll("h1, h2, h3, h4, h5, h6")) {
      const slug = SafeHtml.slug(heading.textContent)
      const count = used.get(slug) ?? 0
      used.set(slug, count + 1)
      heading.id = `md-${slug}${count > 0 ? `-${count}` : ""}`
    }
    for (const link of content.querySelectorAll('a[href^="#"]')) {
      const target = link.getAttribute("href")!.slice(1)
      link.setAttribute("href", `#md-${SafeHtml.slug(target)}`)
    }
  }

  // 与 GitHub 相同：转小写，去掉标点，空格换成连字符
  private static slug(text: string): string {
    let decoded = text
    try {
      decoded = decodeURIComponent(text)
    } catch {
      // 含有单独的 %，不是编码后的文字
    }
    return decoded
      .trim()
      .toLowerCase()
      .replaceAll(/[^\p{L}\p{N}\p{M}_\- ]/gu, "")
      .replaceAll(" ", "-")
  }

  private static createPurify() {
    const purify = createDOMPurify(window)
    purify.addHook("afterSanitizeAttributes", (node) => {
      switch (node.tagName) {
        case "IMG":
          // 页面用 https 打开时，http 图片会被浏览器拦截
          if (!/^(https:|\/)/i.test(node.getAttribute("src") ?? "")) {
            node.replaceWith(node.getAttribute("alt") ?? "")
          }
          node.setAttribute("loading", "lazy")
          node.setAttribute("referrerpolicy", "no-referrer")
          break
        case "INPUT":
          // 任务列表的勾选框，只能查看
          if (node.getAttribute("type") !== "checkbox") node.remove()
          node.setAttribute("disabled", "")
          node.setAttribute(
            "aria-label",
            node.hasAttribute("checked") ? t("已勾选") : t("未勾选")
          )
          break
        case "A":
          if (/^https?:/i.test(node.getAttribute("href") ?? "")) {
            node.setAttribute("target", "_blank")
            node.setAttribute("rel", "noopener noreferrer")
          }
          break
      }
    })
    return purify
  }
}
