import { useLayoutEffect, useSyncExternalStore, type ReactNode } from "react"
import { Navigate, useLocation } from "react-router"

import type { AuthApi } from "../lib/auth-api"
import { ReturnPath } from "../lib/return-path"
import type { TokenStore } from "../lib/token-store"

// 登录后才能访问的页面。未登录或登录过期时去登录页，登录后回到这里
export function SignedIn({
  tokens,
  children,
}: {
  tokens: TokenStore
  children: ReactNode
}) {
  const token = useSyncExternalStore(tokens.subscribe, tokens.get)
  const location = useLocation()
  if (token) return children
  return <Navigate to="/login" replace state={ReturnPath.state(location)} />
}

// 登录、注册等未登录时的页面
export function SignedOut({
  tokens,
  redirect = "/",
  children,
}: {
  tokens: TokenStore
  // 登录后要打开的站内路径，默认回到过期前的页面
  redirect?: string
  children: ReactNode
}) {
  const token = useSyncExternalStore(tokens.subscribe, tokens.get)
  const { state } = useLocation()
  if (!token) return children
  return (
    <Navigate to={redirect === "/" ? ReturnPath.of(state) : redirect} replace />
  )
}

// 退出登录是一次页面跳转，这样未保存的修改能够拦住它；之后登录不再回到原页面
export function Logout({ auth }: { auth: AuthApi }) {
  // 先于 Navigate 的跳转执行，否则登录页会因为令牌还在而跳回首页
  useLayoutEffect(() => auth.logout(), [auth])
  return <Navigate to="/login" replace />
}
