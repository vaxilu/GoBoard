import "@goboard/shared/globals.css"

import { ErrorBoundary } from "@goboard/shared/components/error-boundary"
import { I18n, type Messages } from "@goboard/shared/lib/i18n"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"

import { siteApi } from "./api/site"
import { App } from "./App"
import { SiteDocument } from "./site-document"

const locales = import.meta.glob<Messages>("./locales/*.json", {
  import: "default",
})

const [config] = await Promise.all([
  siteApi.initial(),
  I18n.start(
    ["zh-CN", "zh-TW", "en-US", "ja-JP", "ko-KR", "vi-VN", "ru-RU", "fa-IR"],
    (language) => locales[`./locales/${language}.json`]!()
  ),
])
if (config) SiteDocument.apply(config)

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ErrorBoundary>
      <App initialConfig={config} />
    </ErrorBoundary>
  </StrictMode>
)
