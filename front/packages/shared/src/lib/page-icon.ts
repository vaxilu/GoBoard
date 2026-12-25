// 浏览器标签页的图标，没有设置站点图标时使用页面自带的图标
export class PageIcon {
  static show(url: string): void {
    const link = document.querySelector<HTMLLinkElement>("link[rel=icon]")!
    link.dataset.default ??= link.href
    // 自带的图标是 SVG，站点图标不一定是
    link.removeAttribute("type")
    link.href = url || link.dataset.default
  }
}
