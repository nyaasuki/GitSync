import { createContext, use } from 'react'
import type { Session } from './types'

export interface Auth {
  /** 启动时向服务端确认登录态，确认完成前为 true */
  checking: boolean
  /** 确认登录态时后端不可达，正在重试 */
  offline: boolean
  session: Session | null
  /** 失败时抛出 ApiError（401 / 429 等） */
  login: (username: string, password: string, remember: boolean) => Promise<void>
  logout: () => Promise<void>
}

export const AuthContext = createContext<Auth | null>(null)

export function useAuth() {
  const a = use(AuthContext)
  if (!a) throw new Error('useAuth must be used inside <AuthProvider>')
  return a
}
