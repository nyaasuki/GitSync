import { Button, Label, Switch } from '@heroui/react'
import { ArrowDown, ChevronDown, GitBranch, HardDrive, Package, RefreshCw, Tag, Trash2 } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useEffect, useState } from 'react'
import { duration, relativeTime, scheduleLabel, size } from '../lib/format'
import { riseIn, spring } from '../lib/motion'
import { useStore } from '../lib/store-context'
import type { Mirror } from '../lib/types'
import { SourceIcon } from './Brand'
import { AnimatedNumber, ProgressLine, TextSwap } from './motion-primitives'
import { StatusBadge } from './StatusBadge'
import { OptionChip } from './OptionChip'
import { toggleOption } from '../lib/sync-options'

const langColor: Record<string, string> = {
  TypeScript: 'oklch(0.6 0.15 250)',
  JavaScript: 'oklch(0.82 0.15 95)',
  Rust: 'oklch(0.62 0.13 45)',
  Go: 'oklch(0.7 0.12 210)',
}

export function MirrorCard({ mirror: m }: { mirror: Mirror }) {
  const { syncNow, setPaused, removeMirror, updateMirror } = useStore()
  const [open, setOpen] = useState(false)
  // 移除需要点两次：第一次变成「确认移除」，3 秒内不点就恢复
  const [confirming, setConfirming] = useState(false)
  useEffect(() => {
    if (!confirming) return
    const t = setTimeout(() => setConfirming(false), 3000)
    return () => clearTimeout(t)
  }, [confirming])
  const busy = m.status === 'syncing' || m.status === 'queued'
  const [owner, repo] = m.source.split('/')

  return (
    <motion.article
      layout
      variants={riseIn}
      exit={{ opacity: 0, scale: 0.96, filter: 'blur(4px)', transition: { duration: 0.18 } }}
      transition={spring.layout}
      onClick={() => setOpen((o) => !o)}
      className="panel lift group cursor-pointer overflow-hidden p-4"
      style={{ borderRadius: 20 }}
    >
      <motion.div layout="position" className="flex items-start gap-3">
        <div className="grid size-10 shrink-0 place-items-center rounded-xl bg-default">
          <SourceIcon kind="github" className="size-5" />
        </div>
        <div className="min-w-0 flex-1">
          <p className="truncate text-[15px] leading-tight">
            <span className="text-muted">{owner}/</span>
            <span className="font-semibold">{repo}</span>
          </p>
          <p className="mt-1 truncate text-xs text-muted">{m.description || '暂无简介'}</p>
        </div>
        <StatusBadge mirror={m} />
      </motion.div>

      <motion.div layout="position" className="mt-3 flex items-center gap-2 rounded-xl bg-default/60 px-3 py-2 text-xs">
        <ArrowDown className="size-3.5 text-muted" />
        <SourceIcon kind="gitlab" className="size-3.5" />
        <span className="truncate font-mono text-[12px]">{m.target}</span>
      </motion.div>

      <AnimatePresence initial={false}>
        {busy && (
          <motion.div
            key="progress"
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            transition={spring.smooth}
          >
            <div className="flex items-center gap-3 pt-3">
              <ProgressLine value={m.status === 'queued' ? 0 : m.progress} active={m.status === 'syncing'} />
              <span className="w-10 text-right text-xs text-muted">
                {m.status === 'queued' ? '排队' : <AnimatedNumber value={Math.round(m.progress)} format={(n) => `${n}%`} />}
              </span>
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      <motion.div layout="position" className="mt-3 flex items-center gap-3 text-xs text-muted">
        {m.language && (
          <>
            <span className="inline-flex items-center gap-1.5">
              <span className="size-2 rounded-full" style={{ background: langColor[m.language] ?? 'var(--muted)' }} />
              {m.language}
            </span>
            <span>·</span>
          </>
        )}
        <TextSwap id={String(m.lastSyncAt)}>{m.lastSyncAt ? `${relativeTime(m.lastSyncAt)}同步` : '尚未同步'}</TextSwap>
        <div className="ml-auto" onClick={(e) => e.stopPropagation()}>
          <Button
            size="sm"
            variant={m.status === 'failed' ? 'danger-soft' : 'tertiary'}
            isDisabled={busy || m.status === 'paused'}
            onPress={() => syncNow(m.id)}
            className="press"
          >
            <RefreshCw className={`size-3.5 ${m.status === 'syncing' ? 'animate-spin' : ''}`} />
            <TextSwap id={busy ? 'busy' : m.status === 'failed' ? 'retry' : 'sync'}>
              {busy ? '进行中' : m.status === 'failed' ? '重试' : '立即同步'}
            </TextSwap>
          </Button>
        </div>
        {/* 整张卡片可点击展开（鼠标），这个按钮负责键盘与读屏 */}
        <button
          type="button"
          aria-expanded={open}
          aria-controls={`mirror-detail-${m.id}`}
          aria-label={open ? `收起 ${m.source} 详情` : `展开 ${m.source} 详情`}
          onClick={(e) => {
            e.stopPropagation()
            setOpen((o) => !o)
          }}
          className="press -mr-1 grid size-7 place-items-center rounded-lg outline-none hover:bg-default focus-visible:ring-2 focus-visible:ring-focus"
        >
          <motion.span animate={{ rotate: open ? 180 : 0 }} transition={spring.snappy} className="grid">
            <ChevronDown className="size-4" />
          </motion.span>
        </button>
      </motion.div>

      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            key="detail"
            id={`mirror-detail-${m.id}`}
            initial={{ opacity: 0, height: 0, filter: 'blur(4px)' }}
            animate={{ opacity: 1, height: 'auto', filter: 'blur(0px)' }}
            exit={{ opacity: 0, height: 0, filter: 'blur(4px)' }}
            transition={spring.layout}
            onClick={(e) => e.stopPropagation()}
            className="cursor-default"
          >
            <div className="mt-4 border-t border-border pt-4">
              {m.lastError && (
                <div className="mb-3 rounded-xl bg-danger-soft px-3 py-2 font-mono text-[12px] text-danger-soft-foreground">{m.lastError}</div>
              )}
              <dl className="grid grid-cols-4 gap-2 text-xs">
                {[
                  ['仓库大小', size(m.sizeMB)],
                  ['分支', <span key="b" className="inline-flex items-center gap-1"><GitBranch className="size-3" />{m.branches}</span>],
                  ['标签', <span key="t" className="inline-flex items-center gap-1"><Tag className="size-3" />{m.tags}</span>],
                  ['上次耗时', duration(m.lastDurationMs)],
                ].map(([k, v], i) => (
                  <div key={i} className="rounded-xl bg-default/60 px-2.5 py-2">
                    <dt className="text-muted">{k}</dt>
                    <dd className="tabular mt-0.5 font-medium">{v}</dd>
                  </div>
                ))}
              </dl>
              <div className="mt-3 flex flex-wrap items-center gap-1.5 text-[11px]">
                <Pill on>{scheduleLabel(m.schedule)}</Pill>
                {(
                  [
                    { key: 'syncTags', label: 'Tags', icon: Tag },
                    { key: 'syncLfs', label: 'LFS', icon: HardDrive },
                    { key: 'syncReleases', label: 'Releases', icon: Package },
                  ] as const
                ).map((o) => (
                  <OptionChip
                    key={o.key}
                    size="sm"
                    label={o.label}
                    icon={o.icon}
                    selected={m[o.key]}
                    disabled={busy}
                    onToggle={() => {
                      const { syncTags, syncLfs, syncReleases } = toggleOption(m, o.key)
                      updateMirror(m.id, { syncTags, syncLfs, syncReleases })
                    }}
                  />
                ))}
                {m.nextRunAt && <span className="ml-auto self-center text-muted">下次：{relativeTime(m.nextRunAt)}</span>}
              </div>
              <div className="mt-4 flex items-center justify-between">
                <Switch size="sm" isSelected={m.enabled} isDisabled={busy} onChange={(on) => setPaused(m.id, !on)} className="flex-row items-center gap-2">
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                  <Switch.Content>
                    <Label className="text-xs">启用镜像</Label>
                  </Switch.Content>
                </Switch>
                <Button
                  size="sm"
                  variant={confirming ? 'danger' : 'ghost'}
                  className={confirming ? '' : 'text-danger'}
                  onPress={() => (confirming ? removeMirror(m.id) : setConfirming(true))}
                  isDisabled={busy}
                >
                  <Trash2 className="size-3.5" />
                  <TextSwap id={confirming ? 'confirm' : 'idle'}>{confirming ? '确认移除' : '移除'}</TextSwap>
                </Button>
              </div>
            </div>
          </motion.div>
        )}
      </AnimatePresence>
    </motion.article>
  )
}

function Pill({ on, children }: { on: boolean; children: React.ReactNode }) {
  return (
    <span className={`rounded-full px-2 py-0.5 ${on ? 'bg-accent-soft text-accent-soft-foreground' : 'bg-default text-muted line-through decoration-muted/50'}`}>
      {children}
    </span>
  )
}
