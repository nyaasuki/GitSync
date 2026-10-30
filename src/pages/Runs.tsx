import { CircleCheck, CircleX, Clock4, MousePointerClick, Webhook } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { Segmented } from '../components/motion-primitives'
import { clock, duration, relativeTime } from '../lib/format'
import { riseIn, spring, stagger } from '../lib/motion'
import { useStore } from '../lib/store-context'
import type { RunTrigger } from '../lib/types'

const triggerMeta: Record<RunTrigger, { label: string; icon: typeof Clock4 }> = {
  schedule: { label: '定时', icon: Clock4 },
  manual: { label: '手动', icon: MousePointerClick },
  webhook: { label: 'Webhook', icon: Webhook },
}

export function Runs() {
  const { runs, mirrors } = useStore()
  const [result, setResult] = useState<'all' | 'success' | 'failed'>('all')
  const [open, setOpen] = useState<string | null>(null)
  const shown = runs.filter((r) => result === 'all' || r.result === result)

  return (
    <div className="flex flex-col gap-4">
      <Segmented
        ariaLabel="按结果筛选"
        value={result}
        onChange={setResult}
        options={[
          { value: 'all', label: '全部', count: runs.length },
          { value: 'success', label: '成功', count: runs.filter((r) => r.result === 'success').length },
          { value: 'failed', label: '失败', count: runs.filter((r) => r.result === 'failed').length },
        ]}
      />

      <motion.div variants={stagger(0.03)} initial="initial" animate="animate" className="panel overflow-hidden">
        <div className="grid grid-cols-[1.6fr_0.7fr_0.7fr_0.7fr_0.8fr] gap-4 border-b border-border px-5 py-3 text-xs font-medium text-muted max-md:hidden">
          <span>镜像</span>
          <span>触发方式</span>
          <span>耗时</span>
          <span>变更</span>
          <span className="text-right">时间</span>
        </div>
        <AnimatePresence initial={false} mode="popLayout">
          {shown.map((r) => {
            const m = mirrors.find((x) => x.id === r.mirrorId)
            const T = triggerMeta[r.trigger]
            const expanded = open === r.id
            return (
              <motion.div key={r.id} layout variants={riseIn} exit={{ opacity: 0 }} transition={spring.layout} className="border-b border-border last:border-0">
                <button
                  onClick={() => setOpen(expanded ? null : r.id)}
                  aria-expanded={expanded}
                  className="grid w-full grid-cols-[1.6fr_0.7fr_0.7fr_0.7fr_0.8fr] items-center gap-4 px-5 py-3 text-left text-sm transition-[background-color] duration-[var(--duration-quick)] hover:bg-default/50 max-md:grid-cols-[1fr_auto]"
                >
                  <span className="flex min-w-0 items-center gap-2.5">
                    {r.result === 'success' ? <CircleCheck className="size-4 shrink-0 text-success" /> : <CircleX className="size-4 shrink-0 text-danger" />}
                    <span className="truncate font-medium">{r.source}</span>
                    {!m && <span className="shrink-0 text-xs text-muted">已移除</span>}
                  </span>
                  <span className="inline-flex items-center gap-1.5 text-muted max-md:hidden">
                    <T.icon className="size-3.5" />
                    {T.label}
                  </span>
                  <span className="tabular text-muted max-md:hidden">{duration(r.durationMs)}</span>
                  <span className="tabular text-muted max-md:hidden">{r.result === 'success' ? `${r.refsUpdated} 个引用` : '—'}</span>
                  <span className="text-right text-xs text-muted">
                    {clock(r.startedAt)} · {relativeTime(r.startedAt)}
                  </span>
                </button>
                <AnimatePresence initial={false}>
                  {expanded && (
                    <motion.div
                      initial={{ height: 0, opacity: 0 }}
                      animate={{ height: 'auto', opacity: 1 }}
                      exit={{ height: 0, opacity: 0 }}
                      transition={spring.layout}
                      className="overflow-hidden"
                    >
                      <pre className="mx-5 mb-4 overflow-x-auto rounded-2xl bg-[oklch(0.2_0.01_260)] p-4 font-mono text-[12px] leading-relaxed text-[oklch(0.88_0.01_260)]">
                        {r.log.map((line, i) => (
                          <motion.div
                            key={i}
                            initial={{ opacity: 0, x: -6 }}
                            animate={{ opacity: 1, x: 0 }}
                            transition={{ delay: i * 0.04, ...spring.snappy }}
                            className={line.startsWith('✓') ? 'text-[oklch(0.8_0.15_150)]' : line.startsWith('✗') || line.startsWith('remote') ? 'text-[oklch(0.75_0.15_25)]' : line.startsWith('$') ? 'text-[oklch(0.8_0.1_250)]' : ''}
                          >
                            {line}
                          </motion.div>
                        ))}
                      </pre>
                    </motion.div>
                  )}
                </AnimatePresence>
              </motion.div>
            )
          })}
        </AnimatePresence>
      </motion.div>
    </div>
  )
}
