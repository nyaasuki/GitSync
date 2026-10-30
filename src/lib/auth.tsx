import { useEffect, useMemo, useState, type ReactNode } from 'react'
import { api, ApiError, setUnauthorizedHandler } from './api'
import { AuthContext, type Auth } from './auth-context'
import type { Session } from './types'

// 会话令牌放在服务端下发的 HttpOnly Cookie 里，前端读不到也不保存；
// 这里只记住「当前是谁」，刷新页面时通过 /api/auth/me 恢复
export function AuthProvider({ children }: { children: ReactNode }) {
  const [session, setSession] = useState<Session | null>(null)
  const [checking, setChecking] = useState(true)
  const [offline, setOffline] = useState(false)

  useEffect(() => {
    let alive = true
    let timer: ReturnType<typeof setTimeout>
    // 只有 401 才算「未登录」；后端重启或网络抖动时保持等待并重试，不把用户踢回登录页
    const check = (attempt: number) =>
      api.me().then(
        (s) => {
          if (!alive) return
          setSession(s)
          setOffline(false)
          setChecking(false)
        },
        (err) => {
          if (!alive) return
          if (err instanceof ApiError && err.status === 401) {
            setSession(null)
            setOffline(false)
            setChecking(false)
            return
          }
          setOffline(true)
          timer = setTimeout(() => check(attempt + 1), Math.min(10_000, 1000 * 2 ** attempt))
        },
      )
    check(0)
    // 任何接口返回 401（会话过期、密码被重置）都退回登录页
    setUnauthorizedHandler(() => setSession(null))
    return () => {
      alive = false
      clearTimeout(timer)
      setUnauthorizedHandler(null)
    }
  }, [])

  const auth = useMemo<Auth>(
    () => ({
      checking,
      offline,
      session,
      login: async (username, password, remember) => {
        setSession(await api.login(username.trim(), password, remember))
      },
      logout: async () => {
        try {
          await api.logout()
        } finally {
          setSession(null)
        }
      },
    }),
    [checking, offline, session],
  )

  return <AuthContext value={auth}>{children}</AuthContext>
}
