// 前后端边界：所有请求都经过这里。接口说明见 docs/backend.md
import type { HourBucket, InstanceInfo, Mirror, Session, Settings, SettingsInput, SyncRun } from './types'

/** 服务端返回的错误；message 是可以直接展示给用户的中文 */
export class ApiError extends Error {
  status: number
  data: Record<string, unknown>
  constructor(status: number, message: string, data: Record<string, unknown> = {}) {
    super(message)
    this.status = status
    this.data = data
  }
}

/** 会话失效时由 AuthProvider 订阅，用于退回登录页 */
let onUnauthorized: (() => void) | null = null
export function setUnauthorizedHandler(fn: (() => void) | null) {
  onUnauthorized = fn
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  let res: Response
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: {
        Accept: 'application/json',
        ...(body !== undefined ? { 'Content-Type': 'application/json' } : {}),
        // 服务端对所有改写类请求校验此头，用于防 CSRF
        ...(method !== 'GET' ? { 'X-GitSync': '1' } : {}),
      },
      body: body !== undefined ? JSON.stringify(body) : undefined,
    })
  } catch {
    throw new ApiError(0, '无法连接到服务器')
  }
  if (res.status === 204) return undefined as T
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    if (res.status === 401 && !path.startsWith('/api/auth/')) onUnauthorized?.()
    const message = (data as { error?: string }).error ?? (res.status >= 500 ? '服务器暂时不可用' : `请求失败（${res.status}）`)
    throw new ApiError(res.status, message, data)
  }
  return data as T
}

type MirrorInput = Pick<Mirror, 'source' | 'schedule' | 'syncLfs' | 'syncTags' | 'syncReleases'> & { target?: string }
export type MirrorPatch = Partial<Pick<Mirror, 'target' | 'schedule' | 'enabled' | 'syncLfs' | 'syncTags' | 'syncReleases'>>

export const api = {
  instanceInfo: () => request<InstanceInfo>('GET', '/api/instance'),

  /** 失败时抛 ApiError：401 带 data.remaining，429 带 data.retryAfter（秒） */
  login: (username: string, password: string, remember: boolean) =>
    request<Session>('POST', '/api/auth/login', { username, password, remember }),
  logout: () => request<void>('POST', '/api/auth/logout'),
  me: () => request<Session>('GET', '/api/auth/me'),

  listMirrors: () => request<Mirror[]>('GET', '/api/mirrors'),
  createMirror: (m: MirrorInput) => request<Mirror>('POST', '/api/mirrors', m),
  updateMirror: (id: string, patch: MirrorPatch) => request<Mirror>('PATCH', `/api/mirrors/${id}`, patch),
  deleteMirror: (id: string) => request<void>('DELETE', `/api/mirrors/${id}`),
  syncMirror: (id: string) => request<Mirror>('POST', `/api/mirrors/${id}/sync`),
  syncAll: () => request<{ queued: number }>('POST', '/api/mirrors/sync-all'),

  listRuns: (limit = 100) => request<SyncRun[]>('GET', `/api/runs?limit=${limit}`),
  hourlyStats: () => request<HourBucket[]>('GET', '/api/stats/hourly'),

  getSettings: () => request<Settings>('GET', '/api/settings'),
  saveSettings: (s: SettingsInput) => request<Settings>('PUT', '/api/settings', s),
  /** 测试 GitLab 连接；token 留空则用已保存的 */
  testConnection: (url: string, token?: string) =>
    request<{ ok: boolean; version?: string; error?: string }>('POST', '/api/settings/test-gitlab', {
      url,
      token: token || undefined,
    }),
}

export type ServerEvent =
  | { type: 'mirror'; data: Mirror }
  | { type: 'mirror.removed'; data: { id: string } }
  | { type: 'run'; data: SyncRun }

/**
 * 订阅服务端推送。EventSource 遇到网络错误会自动重连，但遇到 502 这类错误响应会直接放弃，
 * 所以这里在连接彻底关闭时自己按退避间隔重建。重连成功后调用 onReconnect 重新拉全量，补上断线期间错过的变化。
 */
export function subscribeEvents(onEvent: (e: ServerEvent) => void, onReconnect: () => void): () => void {
  let es: EventSource | null = null
  let stopped = false
  let dropped = false
  let delay = 1000
  let timer: ReturnType<typeof setTimeout> | undefined

  const handle = (type: ServerEvent['type']) => (msg: MessageEvent<string>) => {
    try {
      onEvent({ type, data: JSON.parse(msg.data) } as ServerEvent)
    } catch {
      // 忽略格式错误的事件
    }
  }

  // 服务端每 15 秒发一次 ping；超过 35 秒没收到任何消息，说明连接已经「半死」
  // （例如开发代理或反向代理没把后端断开传过来），主动断开重连
  let lastSeen = Date.now()
  const seen = () => {
    lastSeen = Date.now()
  }
  const watchdog = setInterval(() => {
    if (!stopped && Date.now() - lastSeen > 35_000) {
      es?.close()
      dropped = true
      clearTimeout(timer)
      connect()
    }
  }, 5_000)

  const connect = () => {
    lastSeen = Date.now()
    es = new EventSource('/api/events', { withCredentials: true })
    es.addEventListener('ping', seen)
    es.addEventListener('mirror', seen)
    es.addEventListener('mirror.removed', seen)
    es.addEventListener('run', seen)
    es.addEventListener('mirror', handle('mirror'))
    es.addEventListener('mirror.removed', handle('mirror.removed'))
    es.addEventListener('run', handle('run'))
    es.onopen = () => {
      seen()
      delay = 1000
      if (dropped) {
        dropped = false
        onReconnect()
      }
    }
    es.onerror = () => {
      dropped = true
      if (es?.readyState === EventSource.CLOSED && !stopped) {
        timer = setTimeout(connect, delay)
        delay = Math.min(delay * 2, 15_000)
      }
    }
  }

  connect()
  return () => {
    stopped = true
    clearTimeout(timer)
    clearInterval(watchdog)
    es?.close()
  }
}
