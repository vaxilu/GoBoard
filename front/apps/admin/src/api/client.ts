import { ApiClient } from "@goboard/shared/lib/api-client"
import { AuthApi } from "@goboard/shared/lib/auth-api"
import { TokenStore } from "@goboard/shared/lib/token-store"

export const tokens = new TokenStore("goboard.admin.token")
export const client = new ApiClient("/api/v1/admin", tokens)
export const auth = new AuthApi(client, tokens)

// 标识一次提交，在打开弹窗时生成，重复提交时接口不会重复执行。
// crypto.randomUUID 只能在 HTTPS 页面使用
export function newRequestId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, "0")
  ).join("")
}

export interface Page<T> {
  items: T[]
  total: number
}

// 提供列表、新建、修改、删除四个接口的资源
export class Resource<Item, Input> {
  protected readonly path: string

  constructor(path: string) {
    this.path = path
  }

  list(signal: AbortSignal): Promise<Item[]> {
    return client.get(this.path, signal)
  }

  create(input: Input): Promise<{ id: number }> {
    return client.post(this.path, input)
  }

  async update(id: number, input: Input): Promise<void> {
    await client.put(`${this.path}/${id}`, input)
  }

  async delete(id: number): Promise<void> {
    await client.delete(`${this.path}/${id}`)
  }
}
