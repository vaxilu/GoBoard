import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@goboard/shared/components/card"
import { QueryView } from "@goboard/shared/components/query-view"
import { RankList } from "@goboard/shared/components/rank-list"
import { useAutoRefresh, useQuery } from "@goboard/shared/hooks/use-query"
import type { ComponentProps } from "react"

type RankItem = ComponentProps<typeof RankList>["items"][number]

interface RanksProps<T> {
  title: string
  empty: string
  load: (signal: AbortSignal) => Promise<T[]>
  // 变化后重新读取
  range: string
  format: (value: number) => string
  item: (row: T) => RankItem
}

export function RankCard<T>({
  description,
  unavailable,
  ...props
}: RanksProps<T> & {
  // 按什么数值排列
  description: string
  // 当前范围不能查询时显示的提示
  unavailable?: string
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h3>{props.title}</h3>
        </CardTitle>
        <p className="text-muted-foreground">{description}</p>
      </CardHeader>
      <CardContent>
        {unavailable ? <Notice text={unavailable} /> : <Ranks {...props} />}
      </CardContent>
    </Card>
  )
}

function Ranks<T>({ title, empty, load, range, format, item }: RanksProps<T>) {
  const ranks = useQuery(load, range)
  // 排行需要汇总全部明细，更新得比其他数据慢一些
  useAutoRefresh(ranks, false, 300_000)

  return (
    <QueryView query={ranks}>
      {(rows) =>
        rows.length === 0 ? (
          <Notice text={empty} />
        ) : (
          <RankList label={title} format={format} items={rows.map(item)} />
        )
      }
    </QueryView>
  )
}

function Notice({ text }: { text: string }) {
  return <p className="py-8 text-center text-muted-foreground">{text}</p>
}
