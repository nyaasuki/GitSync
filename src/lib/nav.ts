import { History, LayoutGrid, Settings, Waypoints } from 'lucide-react'

export type Page = 'overview' | 'mirrors' | 'runs' | 'settings'

export const pages: { id: Page; label: string; icon: typeof LayoutGrid }[] = [
  { id: 'overview', label: '总览', icon: LayoutGrid },
  { id: 'mirrors', label: '镜像仓库', icon: Waypoints },
  { id: 'runs', label: '同步记录', icon: History },
  { id: 'settings', label: '设置', icon: Settings },
]

