import { I18n, t } from "./i18n"
import type { TokenStore } from "./token-store"

export class ApiError extends Error {
  // 没有收到 HTTP 响应时为 0
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.name = "ApiError"
    this.status = status
    this.code = code
  }

  static messageOf(error: unknown): string {
    return error instanceof ApiError ? error.message : t("操作失败，请稍后重试")
  }

  static fromBody(status: number, body: unknown): ApiError {
    if (typeof body === "object" && body !== null && "error" in body) {
      const { error } = body
      if (
        typeof error === "object" &&
        error !== null &&
        "code" in error &&
        "message" in error &&
        typeof error.code === "string" &&
        typeof error.message === "string"
      ) {
        return new ApiError(status, error.code, error.message)
      }
    }
    return new ApiError(status, "invalid_response", t("服务异常，请稍后重试"))
  }
}

export class ApiClient {
  private readonly basePath: string
  private readonly tokens: TokenStore

  constructor(basePath: string, tokens: TokenStore) {
    this.basePath = basePath
    this.tokens = tokens
  }

  get<T>(path: string, signal?: AbortSignal): Promise<T> {
    return this.request<T>(path, { signal })
  }

  post<T>(path: string, body?: unknown): Promise<T> {
    return this.write<T>("POST", path, body)
  }

  put<T>(path: string, body: unknown): Promise<T> {
    return this.write<T>("PUT", path, body)
  }

  delete(path: string): Promise<null> {
    return this.write<null>("DELETE", path)
  }

  // 拼接查询参数，忽略空值
  static withQuery(
    path: string,
    params: Record<string, string | number | boolean | null | undefined>
  ): string {
    const query = new URLSearchParams()
    for (const [name, value] of Object.entries(params)) {
      if (value !== "" && value !== null && value !== undefined) {
        query.set(name, String(value))
      }
    }
    return query.size === 0 ? path : `${path}?${query}`
  }

  // 下载文件并由浏览器保存。文件名优先取响应头，其次取 filename。有 body 时用 POST 请求
  async download(
    path: string,
    filename: string,
    body?: unknown
  ): Promise<void> {
    const response = await this.fetch(
      path,
      body === undefined ? {} : ApiClient.withBody("POST", body)
    )
    if (!response.ok) {
      throw ApiError.fromBody(response.status, await this.parseBody(response))
    }
    const disposition = response.headers.get("Content-Disposition") ?? ""
    const link = document.createElement("a")
    link.href = URL.createObjectURL(await response.blob())
    link.download = /filename="?([^";]+)/.exec(disposition)?.[1] ?? filename
    link.click()
    // 等浏览器开始保存后再释放
    setTimeout(() => URL.revokeObjectURL(link.href), 60_000)
  }

  private write<T>(method: string, path: string, body?: unknown): Promise<T> {
    if (body === undefined) return this.request<T>(path, { method })
    return this.request<T>(path, ApiClient.withBody(method, body))
  }

  private static withBody(method: string, body: unknown): RequestInit {
    return {
      method,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }
  }

  private async request<T>(path: string, init: RequestInit): Promise<T> {
    const response = await this.fetch(path, init)
    const body = await this.parseBody(response, init.signal)
    if (
      !response.ok ||
      typeof body !== "object" ||
      body === null ||
      !("data" in body)
    ) {
      throw ApiError.fromBody(response.status, body)
    }
    return body.data as T
  }

  private async fetch(path: string, init: RequestInit): Promise<Response> {
    const token = this.tokens.get()
    const headers = new Headers(init.headers)
    headers.set("Accept-Language", I18n.language)
    if (token) headers.set("Authorization", `Bearer ${token}`)

    const response = await this.send(this.basePath + path, { ...init, headers })

    // 只清除本次请求携带的令牌：登录失败的 401 不带令牌，迟到的旧响应不能清掉新令牌
    if (response.status === 401 && token && token === this.tokens.get()) {
      this.tokens.clear()
    }
    return response
  }

  private async send(url: string, init: RequestInit): Promise<Response> {
    try {
      return await fetch(url, init)
    } catch (error) {
      if (init.signal?.aborted) throw error
      throw new ApiError(0, "network_error", t("网络连接失败，请稍后重试"))
    }
  }

  // 网关等中间层可能返回非 JSON 内容，此时返回 undefined
  private async parseBody(
    response: Response,
    signal?: AbortSignal | null
  ): Promise<unknown> {
    try {
      return await response.json()
    } catch (error) {
      if (signal?.aborted) throw error
      return undefined
    }
  }
}
