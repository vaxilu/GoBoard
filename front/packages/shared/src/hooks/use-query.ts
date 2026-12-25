import { useCallback, useEffect, useEffectEvent, useRef, useState } from "react"

import { ApiError } from "../lib/api-client"

const REFRESH_INTERVAL = 30_000
const REFRESH_TIMEOUT = 60_000

export interface Query<T> {
  data: T | undefined
  // data 是否为当前 key 的结果，为 false 时仍是上一个 key 的
  current: boolean
  error: string | undefined
  pending: boolean
  reload: () => void
  // 在后台重新加载，不显示加载状态，失败时保留现有数据
  refresh: () => void
  // 是否有请求还没有返回，包括后台刷新
  isLoading: () => boolean
  // 距离上次成功读取的毫秒数
  age: () => number
}

// key 变化时重新请求并取消上一次请求；请求期间 data 保留上一次的结果。
// retry 用于没有重试按钮的请求：失败后自动重试，间隔从 1 秒起每次加倍，最长 30 秒
export function useQuery<T>(
  load: (signal: AbortSignal) => Promise<T>,
  key = "",
  { retry = false }: { retry?: boolean } = {}
): Query<T> {
  const [data, setData] = useState<T>()
  const [loadedKey, setLoadedKey] = useState<string>()
  const [error, setError] = useState<string>()
  const [pending, setPending] = useState(true)
  const [version, setVersion] = useState(0)
  const failures = useRef(0)
  const background = useRef(false)
  const loading = useRef(false)
  const loadedAt = useRef(0)
  const onLoad = useEffectEvent(load)

  useEffect(() => {
    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout> | undefined
    const silent = background.current
    background.current = false
    if (!silent) setPending(true)
    loading.current = true
    // 请求可能一直没有结果，后台刷新超时后放弃，否则不会再自动刷新
    if (silent) {
      timer = setTimeout(() => {
        controller.abort()
        loading.current = false
      }, REFRESH_TIMEOUT)
    }
    onLoad(controller.signal).then(
      (result) => {
        if (controller.signal.aborted) return
        loading.current = false
        loadedAt.current = Date.now()
        failures.current = 0
        setData(result)
        setLoadedKey(key)
        setError(undefined)
        setPending(false)
      },
      (reason: unknown) => {
        if (controller.signal.aborted) return
        loading.current = false
        if (silent) return
        setError(ApiError.messageOf(reason))
        setPending(false)
        if (retry) {
          const delay = Math.min(30_000, 1000 * 2 ** failures.current++)
          timer = setTimeout(() => setVersion((value) => value + 1), delay)
        }
      }
    )
    return () => {
      clearTimeout(timer)
      controller.abort()
    }
  }, [key, version, retry])

  const reload = useCallback(() => setVersion((value) => value + 1), [])

  const refresh = useCallback(() => {
    background.current = true
    setVersion((value) => value + 1)
  }, [])

  const isLoading = useCallback(() => loading.current, [])

  const age = useCallback(() => Date.now() - loadedAt.current, [])

  return {
    data,
    current: loadedKey === key,
    error,
    pending,
    reload,
    refresh,
    isLoading,
    age,
  }
}

// 默认每 30 秒在后台重新加载一次，页面不可见、paused 或上一次请求还没有返回时跳过。
// 页面重新可见时，数据超过一个间隔则立即加载
export function useAutoRefresh(
  query: Query<unknown>,
  paused: boolean,
  interval = REFRESH_INTERVAL
): void {
  // 数据早于 age 毫秒前读取时才刷新
  const refresh = useEffectEvent((age: number) => {
    if (
      !document.hidden &&
      !query.pending &&
      !query.isLoading() &&
      query.age() >= age
    ) {
      query.refresh()
    }
  })

  useEffect(() => {
    if (paused) return
    // 从读取完成到下一次定时不足一个间隔，这里只跳过刚刚读取过的
    const timer = setInterval(() => refresh(interval / 2), interval)
    const onVisible = () => refresh(interval)
    document.addEventListener("visibilitychange", onVisible)
    return () => {
      clearInterval(timer)
      document.removeEventListener("visibilitychange", onVisible)
    }
  }, [paused, interval])
}
