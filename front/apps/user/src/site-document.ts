import { PageIcon } from "@goboard/shared/lib/page-icon"

import type { SiteConfig } from "./api/site"

// 站点配置中不由组件显示的部分：标题和标签页图标
export class SiteDocument {
  static apply({ name, logo_url }: SiteConfig): void {
    document.title = name
    PageIcon.show(logo_url)
  }
}
