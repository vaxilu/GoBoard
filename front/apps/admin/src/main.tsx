import "@goboard/shared/globals.css"

import { I18n, type Messages } from "@goboard/shared/lib/i18n"
import { StrictMode } from "react"
import { createRoot } from "react-dom/client"
import { createBrowserRouter, useRouteError } from "react-router"
import { RouterProvider } from "react-router/dom"

import { AddressGuard } from "./AddressGuard"
import { App } from "./App"
import { basePath } from "./base-path"

const locales = import.meta.glob<Messages>("./locales/*.json", {
  import: "default",
})

await I18n.start(["zh-CN", "en-US", "ru-RU"], (language) =>
  locales[`./locales/${language}.json`]!()
)

// 交给外层的 AddressGuard 显示
function Rethrow(): never {
  throw useRouteError()
}

// 页面路由在 App 中；这里用 createBrowserRouter 是为了支持 useBlocker
const router = createBrowserRouter(
  [{ path: "*", element: <App />, errorElement: <Rethrow /> }],
  { basename: basePath }
)

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <AddressGuard>
      <RouterProvider router={router} />
    </AddressGuard>
  </StrictMode>
)
