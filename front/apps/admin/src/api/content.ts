import { client, Resource } from "./client"

// 公告与知识库文章共有的接口。列表不含正文，编辑前用 get 取完整内容
export class ContentResource<
  Item extends { id: number },
  Input,
  Detail,
> extends Resource<Item, Input> {
  get(id: number, signal: AbortSignal): Promise<Detail> {
    return client.get(`${this.path}/${id}`, signal)
  }

  async setVisible(id: number, visible: boolean): Promise<void> {
    await client.put(`${this.path}/${id}/visible`, { visible })
  }

  // moved 是 all 中全部或部分条目的新顺序
  async sort(all: Item[], moved: number[]): Promise<void> {
    await client.post(`${this.path}/sort`, {
      ids: ContentResource.reorder(
        all.map(({ id }) => id),
        moved
      ),
    })
  }

  // moved 中的条目按新顺序填入它们原来占据的位置，其余条目不动
  static reorder(all: number[], moved: number[]): number[] {
    const slots = new Set(moved)
    let next = 0
    return all.map((id) => (slots.has(id) ? moved[next++]! : id))
  }
}
