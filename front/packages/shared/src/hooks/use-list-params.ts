import { useSearchParams } from "react-router"

import type { Sort } from "../lib/list-state"
import { Paging } from "../lib/paging"

// 页码、筛选与排序保存在地址栏，刷新和后退时保留
export function useListParams() {
  const [params, setParams] = useSearchParams()
  const page = Paging.parse(params)

  // 地址栏里写成 key 或 -key，负号表示降序，可以原样传给接口
  const order = params.get("sort") ?? ""
  const sort: Sort | undefined = order
    ? { key: order.replace(/^-/, ""), desc: order.startsWith("-") }
    : undefined

  // 连续修改时页面可能还没有重新渲染，params 是旧的，以地址栏为准
  const current = () => new URLSearchParams(window.location.search)

  // 与 useState 的更新函数用法相同，update 的参数是最新的页码
  function setPage(
    update: (page: Paging) => Paging,
    options?: { replace: boolean }
  ) {
    const updated = current()
    const next = update(Paging.parse(updated))
    updated.set("page", String(next.page))
    updated.set("page_size", String(next.page_size))
    setParams(updated, options)
    window.scrollTo(0, 0)
  }

  // 修改筛选条件后回到第一页。日期等逐步输入的条件用 replace，不为中间值留下历史记录
  function setFilters(
    values: Record<string, string>,
    options?: { replace: boolean }
  ) {
    const updated = current()
    updated.delete("page")
    for (const [name, value] of Object.entries(values)) {
      if (value === "") updated.delete(name)
      else updated.set(name, value)
    }
    setParams(updated, options)
  }

  function setFilter(
    name: string,
    value: string,
    options?: { replace: boolean }
  ) {
    setFilters({ [name]: value }, options)
  }

  function setSort(next: Sort | undefined) {
    setFilter("sort", next ? `${next.desc ? "-" : ""}${next.key}` : "")
  }

  return { params, page, sort, setPage, setFilter, setFilters, setSort }
}
