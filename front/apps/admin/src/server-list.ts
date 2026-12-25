import type { Sort } from "@goboard/shared/lib/list-state"

import type { ServerSummary } from "./api/servers"

export interface ServerFilter {
  q: string
  protocol: string
  groupId: string
  tag: string
  state: string
}

const sortValues: Record<string, (server: ServerSummary) => string | number> = {
  name: (server) => server.name,
  rate: (server) => server.current_rate_percent,
  online_users: (server) => server.online_users,
  traffic: (server) => server.upload + server.download,
}

// 节点数量有限，列表一次取回，筛选与排序在页面上完成
export class ServerList {
  static tags(servers: ServerSummary[]): string[] {
    return [...new Set(servers.flatMap(({ tags }) => tags))].sort((a, b) =>
      a.localeCompare(b)
    )
  }

  static view(
    servers: ServerSummary[],
    filter: ServerFilter,
    sort: Sort | undefined
  ): ServerSummary[] {
    const q = filter.q.toLowerCase()
    const rows = servers.filter(
      (server) =>
        [server.name, server.host, String(server.node_id ?? "")].some((text) =>
          text.toLowerCase().includes(q)
        ) &&
        (!filter.protocol || server.protocol === filter.protocol) &&
        (!filter.groupId ||
          server.group_ids.includes(Number(filter.groupId))) &&
        (!filter.tag || server.tags.includes(filter.tag)) &&
        (!filter.state || server.state === filter.state)
    )
    const value = sort && sortValues[sort.key]
    if (!value) return rows
    const direction = sort.desc ? -1 : 1
    return rows.sort((a, b) => {
      const [x, y] = [value(a), value(b)]
      return (
        direction *
        (typeof x === "string" ? x.localeCompare(String(y)) : x - Number(y))
      )
    })
  }
}
