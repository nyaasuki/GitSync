export function relativeTime(ts: number | null, now = Date.now()): string {
  if (ts == null) return '从未'
  const diff = ts - now
  const abs = Math.abs(diff)
  const future = diff > 0
  const fmt = (n: number, unit: string) => (future ? `${n} ${unit}后` : `${n} ${unit}前`)
  if (abs < 45_000) return future ? '即将' : '刚刚'
  if (abs < 3_600_000) return fmt(Math.round(abs / 60_000), '分钟')
  if (abs < 86_400_000) return fmt(Math.round(abs / 3_600_000), '小时')
  return fmt(Math.round(abs / 86_400_000), '天')
}

export function duration(ms: number | null): string {
  if (ms == null) return '—'
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} 秒`
  return `${Math.floor(s / 60)} 分 ${s % 60} 秒`
}

export function size(mb: number): string {
  return mb >= 1024 ? `${(mb / 1024).toFixed(1)} GB` : `${Math.round(mb)} MB`
}

export function clock(ts: number): string {
  return new Date(ts).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' })
}

/** 解析 owner/repo、HTTPS 或 SSH 形式的 GitHub 地址 */
export function parseRepo(input: string): string | null {
  const m = input.trim().match(/^(?:https?:\/\/github\.com\/|git@github\.com:)?([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/)
  return m ? `${m[1]}/${m[2]}` : null
}

/** 新建镜像、设置页里可选的同步频率（值是后端的频率代码） */
export const scheduleOptions = [
  { value: '1h', label: '每小时' },
  { value: '6h', label: '每 6 小时' },
  { value: 'daily@03:00', label: '每天 03:00' },
  { value: 'manual', label: '仅手动' },
] as const

export function scheduleLabel(code: string): string {
  if (code === 'manual') return '仅手动'
  if (code === '1h') return '每小时'
  const hours = code.match(/^(\d+)h$/)
  if (hours) return `每 ${hours[1]} 小时`
  const daily = code.match(/^daily@(\d{2}:\d{2})$/)
  if (daily) return `每天 ${daily[1]}`
  return code
}
