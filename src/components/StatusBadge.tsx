import { Chip } from '@heroui/react'
import { CircleCheck, CircleDashed, CircleX, Clock, LoaderCircle, Pause } from 'lucide-react'
import type { Mirror, MirrorStatus } from '../lib/types'
import { TextSwap } from './motion-primitives'

const meta: Record<MirrorStatus, { label: string; color: 'default' | 'accent' | 'success' | 'danger' | 'warning'; icon: React.ReactNode }> = {
  idle: { label: '等待中', color: 'default', icon: <CircleDashed className="size-3" /> },
  queued: { label: '排队中', color: 'warning', icon: <Clock className="size-3" /> },
  syncing: { label: '同步中', color: 'accent', icon: <LoaderCircle className="size-3 animate-spin" /> },
  success: { label: '已同步', color: 'success', icon: <CircleCheck className="size-3" /> },
  failed: { label: '失败', color: 'danger', icon: <CircleX className="size-3" /> },
  paused: { label: '已暂停', color: 'default', icon: <Pause className="size-3" /> },
}

const stageLabel: Record<Mirror['stage'], string> = { fetch: '拉取中', push: '推送中', lfs: 'LFS 上传', releases: '同步 Releases', done: '' }

export function StatusBadge({ mirror }: { mirror: Pick<Mirror, 'status' | 'stage'> }) {
  const m = meta[mirror.status]
  // 同步中细分阶段，文字随阶段模糊切换
  const label = mirror.status === 'syncing' ? stageLabel[mirror.stage] : m.label
  return (
    <Chip size="sm" variant="soft" color={m.color} className="transition-colors duration-[var(--duration-base)]">
      <TextSwap id={`${mirror.status}-${label}`}>
        {m.icon}
        <Chip.Label>{label}</Chip.Label>
      </TextSwap>
    </Chip>
  )
}
