const STORAGE_KEY = "goboard.page_size"

// 列表的页码和每页条数。字段名与接口参数相同，可以直接展开到查询参数里
export class Paging {
  static readonly sizes: readonly number[] = [20, 50, 100]
  // 接口允许的最大页码
  static readonly maxPage = 10_000

  readonly page: number
  readonly page_size: number

  constructor(page: number, pageSize: number) {
    this.page = page
    this.page_size = pageSize
  }

  // 第一页，每页条数取用户上次的选择
  static first(this: void): Paging {
    return new Paging(1, Paging.size(localStorage.getItem(STORAGE_KEY)))
  }

  // 每页条数写在地址栏里时以它为准，后退和分享链接时看到相同的内容
  static parse(params: URLSearchParams): Paging {
    const first = Paging.first()
    const page = Math.trunc(Number(params.get("page"))) || 1
    return new Paging(
      Math.min(Math.max(1, page), Paging.maxPage),
      Paging.size(params.get("page_size"), first.page_size)
    )
  }

  private static size(text: string | null, fallback = Paging.sizes[0]!) {
    const size = Number(text)
    return Paging.sizes.includes(size) ? size : fallback
  }

  // 之后打开的列表沿用这个条数
  static remember(pageSize: number): void {
    try {
      localStorage.setItem(STORAGE_KEY, String(pageSize))
    } catch {
      // 浏览器禁止存储或空间已满时，只对当前列表生效
    }
  }

  // 修改每页条数后回到第一页
  resize(pageSize: number): Paging {
    return new Paging(1, pageSize)
  }

  to(page: number): Paging {
    return new Paging(page, this.page_size)
  }

  pages(total: number): number {
    const pages = Math.ceil(total / this.page_size)
    return Math.min(Math.max(1, pages), Paging.maxPage)
  }

  // 当前页之后还有数据，但接口不允许继续翻页
  truncates(total: number): boolean {
    return (
      this.page === Paging.maxPage && total > Paging.maxPage * this.page_size
    )
  }

  // 一次读取了全部数据的列表，取当前页的部分
  slice<T>(rows: T[]): T[] {
    return rows.slice(
      (this.page - 1) * this.page_size,
      this.page * this.page_size
    )
  }

  // 用作 useQuery 的 key
  toString(): string {
    return `${this.page}/${this.page_size}`
  }
}
