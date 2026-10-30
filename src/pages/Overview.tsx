import { Button } from '@heroui/react'
import { Activity, CircleAlert, Plug, CircleCheck, CircleX, Gauge, Layers, Sparkles, Zap } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { duration, relativeTime } from '../lib/format'
import { riseIn, spring, stagger } from '../lib/motion'
import { useStore } from '../lib/store-context'
import { AnimatedNumber, ProgressLine } from '../components/motion-primitives'
import { StatusBadge } from '../components/StatusBadge'
import { SyncChart } from '../components/SyncChart'
import type { Page } from '../lib/nav'

export function Overview({ onNavigate }: { onNavigate: (p: Page) => void }) {
  const { mirrors, runs, hourly, syncNow, settings } = useStore()
  const needsSetup = !settings?.gitlabUrl || !settings.gitlabToken.set
  const today = hourly.reduce((n, b) => n + b.success + b.failed, 0)
  const failedRuns = hourly.reduce((n, b) => n + b.failed, 0)
  const rate = today ? ((today - failedRuns) / today) * 100 : 100
  const active = mirrors.filter((m) => m.status === 'syncing' || m.status === 'queued')
  const failing = mirrors.filter((m) => m.status === 'failed')

  const tiles = [
    { label: '镜像总数', value: mirrors.length, icon: Layers, hint: `${mirrors.filter((m) => m.status === 'paused').length} 个已暂停` },
    { label: '24 小时同步', value: today, icon: Activity, hint: `平均每小时 ${(today / 24).toFixed(1)} 次` },
    { label: '成功率', value: Math.round(rate * 10) / 10, icon: Gauge, hint: `${failedRuns} 次失败`, format: (n: number) => `${n.toFixed(1)}%` },
    { label: '正在同步', value: active.filter((m) => m.status === 'syncing').length, icon: Zap, hint: `${active.filter((m) => m.status === 'queued').length} 个排队中` },
  ]

  return (
    <motion.div variants={stagger(0.06)} initial="initial" animate="animate" className="flex flex-col gap-4">
      {needsSetup && (
        <motion.div variants={riseIn} className="panel flex flex-wrap items-center gap-4 p-5">
          <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-warning-soft text-warning-soft-foreground">
            <Plug className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="font-semibold">先连接你的 GitLab</p>
            <p className="text-sm text-muted">填写服务器地址和 Personal Access Token 后，镜像才能推送过去。</p>
          </div>
          <Button onPress={() => onNavigate('settings')}>前往设置</Button>
        </motion.div>
      )}
      <div className="grid grid-cols-2 gap-4 xl:grid-cols-4">
        {tiles.map((t) => (
          <motion.div key={t.label} variants={riseIn} className="panel lift p-4">
            <div className="flex items-center justify-between text-sm text-muted">
              {t.label}
              <span className="grid size-8 place-items-center rounded-xl bg-default">
                <t.icon className="size-4 text-foreground" />
              </span>
            </div>
            <p className="mt-2 text-[32px] leading-none font-semibold tracking-tight">
              <AnimatedNumber value={t.value} format={t.format} />
            </p>
            <p className="mt-2 text-xs text-muted">{t.hint}</p>
          </motion.div>
        ))}
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <motion.section variants={riseIn} className="panel p-5 xl:col-span-2">
          <header className="mb-4 flex items-baseline justify-between">
            <div>
              <h2 className="font-semibold">同步活动</h2>
              <p className="text-xs text-muted">过去 24 小时每小时的同步次数</p>
            </div>
          </header>
          <SyncChart data={hourly} />
        </motion.section>

        <motion.section variants={riseIn} className="panel flex flex-col p-5">
          <header className="mb-3 flex items-center justify-between">
            <h2 className="font-semibold">进行中</h2>
            <span className="tabular text-xs text-muted">{active.length} 个任务</span>
          </header>
          <div className="scroll-thin -mx-1 flex max-h-[232px] flex-1 flex-col gap-1 overflow-y-auto px-1">
            <AnimatePresence initial={false} mode="popLayout">
              {active.length === 0 && (
                <motion.div
                  key="empty"
                  initial={{ opacity: 0, scale: 0.96 }}
                  animate={{ opacity: 1, scale: 1 }}
                  exit={{ opacity: 0 }}
                  className="grid flex-1 place-items-center py-8 text-center text-sm text-muted"
                >
                  <div>
                    <Sparkles className="mx-auto mb-2 size-5" />
                    全部镜像都是最新的
                  </div>
                </motion.div>
              )}
              {active.map((m) => (
                <motion.div
                  key={m.id}
                  layout
                  initial={{ opacity: 0, y: 8, filter: 'blur(4px)' }}
                  animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
                  exit={{ opacity: 0, x: 16, filter: 'blur(4px)', transition: { duration: 0.2 } }}
                  transition={spring.layout}
                  className="rounded-xl px-2 py-2.5 hover:bg-default/60"
                >
                  <div className="mb-2 flex items-center justify-between gap-2 text-sm">
                    <span className="truncate font-medium">{m.source}</span>
                    <StatusBadge mirror={m} />
                  </div>
                  <ProgressLine value={m.status === 'queued' ? 0 : m.progress} active={m.status === 'syncing'} />
                </motion.div>
              ))}
            </AnimatePresence>
          </div>
        </motion.section>
      </div>

      <div className="grid gap-4 xl:grid-cols-3">
        <motion.section variants={riseIn} className="panel p-5 xl:col-span-2">
          <header className="mb-2 flex items-center justify-between">
            <h2 className="font-semibold">最近同步</h2>
            <Button size="sm" variant="ghost" onPress={() => onNavigate('runs')}>
              查看全部
            </Button>
          </header>
          {runs.length === 0 && <p className="py-8 text-center text-sm text-muted">还没有同步记录</p>}
          <ul className="flex flex-col">
            <AnimatePresence initial={false}>
              {runs.slice(0, 6).map((r) => {
                const ok = r.result === 'success'
                return (
                  <motion.li
                    key={r.id}
                    layout
                    initial={{ opacity: 0, height: 0 }}
                    animate={{ opacity: 1, height: 'auto' }}
                    transition={spring.layout}
                    className="border-b border-border last:border-0"
                  >
                    <div className="flex items-center gap-3 py-2.5 text-sm">
                      {ok ? <CircleCheck className="size-4 shrink-0 text-success" /> : <CircleX className="size-4 shrink-0 text-danger" />}
                      <span className="min-w-0 flex-1 truncate">
                        <span className="font-medium">{r.source}</span>
                        <span className="text-muted"> · {ok ? `更新 ${r.refsUpdated} 个引用` : '推送失败'}</span>
                      </span>
                      <span className="tabular text-xs text-muted">{duration(r.durationMs)}</span>
                      <span className="w-20 text-right text-xs text-muted">{relativeTime(r.startedAt + r.durationMs)}</span>
                    </div>
                  </motion.li>
                )
              })}
            </AnimatePresence>
          </ul>
        </motion.section>

        <motion.section variants={riseIn} className="panel p-5">
          <header className="mb-3 flex items-center gap-2">
            <h2 className="font-semibold">需要关注</h2>
            {failing.length > 0 && <CircleAlert className="size-4 text-danger" />}
          </header>
          <AnimatePresence initial={false} mode="popLayout">
            {failing.length === 0 ? (
              <motion.p key="ok" initial={{ opacity: 0 }} animate={{ opacity: 1 }} className="py-6 text-center text-sm text-muted">
                没有失败的镜像 🎉
              </motion.p>
            ) : (
              failing.map((m) => (
                <motion.div
                  key={m.id}
                  layout
                  initial={{ opacity: 0, scale: 0.96 }}
                  animate={{ opacity: 1, scale: 1 }}
                  exit={{ opacity: 0, scale: 0.96, filter: 'blur(4px)' }}
                  transition={spring.layout}
                  className="mb-2 rounded-2xl bg-danger-soft p-3"
                >
                  <p className="text-sm font-medium">{m.source}</p>
                  <p className="mt-1 line-clamp-2 font-mono text-[11px] text-danger-soft-foreground">{m.lastError}</p>
                  <div className="mt-2 flex items-center justify-between">
                    <span className="text-xs text-muted">{relativeTime(m.lastSyncAt)}</span>
                    <Button size="sm" variant="danger" onPress={() => syncNow(m.id)}>
                      重试
                    </Button>
                  </div>
                </motion.div>
              ))
            )}
          </AnimatePresence>
        </motion.section>
      </div>
    </motion.div>
  )
}
