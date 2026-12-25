import { lazy, type ComponentType } from "react"

// 按需加载的页面：page(() => import("./pages/UsersPage"), "UsersPage")
export function page<Name extends string, Props = object>(
  load: () => Promise<Record<Name, ComponentType<Props>>>,
  name: Name
) {
  return lazy(async () => ({ default: (await load())[name] }))
}
