import { createContext, use } from 'react'
import type { MirrorPatch } from './api'
import type { HourBucket, Mirror, Settings, SettingsInput, SyncRun } from './types'

export interface State {
  loaded: boolean
  /** 首次加载失败时的错误信息（例如后端没启动） */
  loadError: string | null
  mirrors: Mirror[]
  runs: SyncRun[]
  hourly: HourBucket[]
  settings: Settings | null
}

export type NewMirror = Pick<Mirror, 'source' | 'schedule' | 'syncLfs' | 'syncTags' | 'syncReleases'> & { target?: string }

export interface Store extends State {
  /** 每 30 秒刷新一次，让「x 分钟前」这类相对时间保持准确 */
  now: number
  reload: () => void
  // 以下操作失败时会自动弹出错误通知，调用方一般无需处理
  syncNow: (id: string) => Promise<void>
  syncAll: () => Promise<void>
  setPaused: (id: string, paused: boolean) => Promise<void>
  updateMirror: (id: string, patch: MirrorPatch) => Promise<void>
  removeMirror: (id: string) => Promise<void>
  // 以下两个失败时抛出 ApiError，由表单就地展示错误
  addMirror: (m: NewMirror) => Promise<void>
  saveSettings: (s: SettingsInput) => Promise<void>
}

export const StoreContext = createContext<Store | null>(null)

export function useStore() {
  const s = use(StoreContext)
  if (!s) throw new Error('useStore must be used inside <StoreProvider>')
  return s
}
