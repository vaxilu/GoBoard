import { Component, type ReactNode } from "react"

import { t } from "../lib/i18n"
import { Button } from "./button"

// 页面代码加载失败（如发布新版本后旧文件已不存在）或渲染出错时提供重新加载入口
export class ErrorBoundary extends Component<
  // reloadable 为 false 时不显示重新加载，由外层说明原因
  { children: ReactNode; reloadable?: boolean },
  { failed: boolean }
> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (!this.state.failed) return this.props.children
    if (this.props.reloadable === false) return null
    return (
      <div className="grid justify-items-center gap-4 p-12">
        <p role="alert">{t("页面加载失败")}</p>
        <Button onClick={() => window.location.reload()}>
          {t("重新加载")}
        </Button>
      </div>
    )
  }
}
