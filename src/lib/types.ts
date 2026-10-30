export type MirrorStatus = 'idle' | 'queued' | 'syncing' | 'success' | 'failed' | 'paused'

export type SyncStage = 'fetch' | 'push' | 'lfs' | 'releases' | 'done'

export interface Mirror {
  id: string
  /** GitHub 源，形如 owner/repo */
  source: string
  /** GitLab 目标路径，形如 group/sub/repo */
  target: string
  description: string
  language: string
  status: MirrorStatus
  /** 0-100，仅 syncing 时有意义 */
  progress: number
  stage: SyncStage
  /** 频率代码：1h | 6h | 12h | daily@HH:MM | manual */
  schedule: string
  /** false 时 status 为 paused */
  enabled: boolean
  lastSyncAt: number | null
  nextRunAt: number | null
  lastDurationMs: number | null
  lastError: string | null
  sizeMB: number
  branches: number
  tags: number
  syncLfs: boolean
  syncTags: boolean
  syncReleases: boolean
}

export type RunResult = 'success' | 'failed'
export type RunTrigger = 'schedule' | 'manual' | 'webhook'

export interface SyncRun {
  id: string
  mirrorId: string
  /** 冗余保存的 owner/repo，镜像删除后仍可展示 */
  source: string
  startedAt: number
  durationMs: number
  result: RunResult
  trigger: RunTrigger
  /** 本次推送的变更引用数 */
  refsUpdated: number
  transferredMB: number
  log: string[]
}

/** 令牌只写不读：服务端只告诉前端是否已配置和末尾几位 */
export interface TokenView {
  set: boolean
  hint: string
}

export interface Settings {
  gitlabUrl: string
  gitlabToken: TokenView
  githubToken: TokenView
  defaultGroup: string
  concurrency: number
  defaultSchedule: string
  notifyOnFailure: boolean
  autoCreateProject: boolean
  protectDefaultBranch: boolean
}

/** PUT /api/settings：令牌字段省略 = 不变，'' = 清除，其他 = 替换 */
export type SettingsInput = Omit<Settings, 'gitlabToken' | 'githubToken'> & {
  gitlabToken?: string
  githubToken?: string
}

export interface HourBucket {
  hour: number
  success: number
  failed: number
}

export interface User {
  username: string
  displayName: string
}

/** 会话令牌在 HttpOnly Cookie 里，前端只拿到用户信息和到期时间 */
export interface Session {
  user: User
  expiresAt: number
}

/** 单租户：整个部署只有一个实例，登录页据此展示实例信息 */
export interface InstanceInfo {
  name: string
  gitlabHost: string
  version: string
}
