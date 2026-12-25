export interface Sort {
  key: string
  desc: boolean
}

// 跨页保留的行选择。all 表示选中全部符合当前筛选条件的行，由接口按筛选条件处理，此时 ids 为空
export interface Selection {
  ids: ReadonlySet<number>
  all: boolean
}

export class Selections {
  static readonly none: Selection = { ids: new Set(), all: false }

  static count({ ids, all }: Selection, total: number): number {
    return all ? total : ids.size
  }

  static has({ ids, all }: Selection, id: number): boolean {
    return all || ids.has(id)
  }

  // 选中或取消若干行。“全部”状态下取消某些行，退回为只选中当前页的其余行
  static toggle(
    selection: Selection,
    changed: number[],
    checked: boolean,
    page: number[]
  ): Selection {
    if (selection.all && checked) return selection
    const ids = new Set(selection.all ? page : selection.ids)
    for (const id of changed) {
      if (checked) ids.add(id)
      else ids.delete(id)
    }
    return { ids, all: false }
  }
}

// 用户隐藏的列，按列表名保存在本地
export class HiddenColumns {
  private readonly storageKey: string

  constructor(list: string) {
    this.storageKey = `goboard.columns.${list}`
  }

  // 用户没有调整过时使用 defaults
  load(defaults: string[] = []): string[] {
    const saved = localStorage.getItem(this.storageKey)
    if (saved === null) return defaults
    return saved === "" ? [] : saved.split(",")
  }

  save(keys: string[]): void {
    localStorage.setItem(this.storageKey, keys.join(","))
  }
}
