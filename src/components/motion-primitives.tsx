import { AnimatePresence, LayoutGroup, motion, useReducedMotion } from 'motion/react'
import { useId, type ReactNode } from 'react'
import { blurSwap, spring } from '../lib/motion'

/** 数字逐位翻入，带模糊与错峰（数值变化时只有变化的位会动） */
export function AnimatedNumber({ value, format = (n) => n.toLocaleString('zh-CN'), className }: {
  value: number
  format?: (n: number) => string
  className?: string
}) {
  const reduce = useReducedMotion()
  const chars = format(value).split('')
  return (
    <span className={`tabular inline-flex overflow-hidden ${className ?? ''}`}>
      {/* 逐位动画对读屏软件不友好，另给一份完整文本 */}
      <span className="sr-only">{format(value)}</span>
      {chars.map((c, i) => {
        // 以「从右数的位置」作为 key，进位时低位先动
        const pos = chars.length - i
        return (
          <span key={pos} className="relative inline-block" aria-hidden>
            <AnimatePresence mode="popLayout" initial={false}>
              <motion.span
                key={c}
                className="inline-block"
                initial={reduce ? false : { y: '70%', opacity: 0, filter: 'blur(4px)' }}
                animate={{ y: 0, opacity: 1, filter: 'blur(0px)' }}
                exit={{ y: '-70%', opacity: 0, filter: 'blur(4px)' }}
                transition={{ ...spring.snappy, delay: (chars.length - pos) * 0.025 }}
              >
                {c}
              </motion.span>
            </AnimatePresence>
          </span>
        )
      })}
    </span>
  )
}

/** 文本状态切换：旧字模糊上移淡出，新字模糊下移淡入 */
export function TextSwap({ children, id, className }: { children: ReactNode; id: string; className?: string }) {
  return (
    <span className={`relative inline-flex ${className ?? ''}`}>
      <AnimatePresence mode="popLayout" initial={false}>
        <motion.span
          key={id}
          variants={blurSwap}
          initial="initial"
          animate="animate"
          exit="exit"
          transition={{ duration: 0.22, ease: [0.32, 0.72, 0, 1] }}
          className="inline-flex items-center gap-1.5 whitespace-nowrap"
        >
          {children}
        </motion.span>
      </AnimatePresence>
    </span>
  )
}

/** 分段控件，选中背景随弹簧滑动 */
export function Segmented<T extends string>({ value, onChange, options, size = 'md', ariaLabel }: {
  value: T
  onChange: (v: T) => void
  options: { value: T; label: ReactNode; count?: number }[]
  size?: 'sm' | 'md'
  ariaLabel: string
}) {
  const group = useId()
  const pad = size === 'sm' ? 'px-2.5 py-1 text-xs' : 'px-3.5 py-1.5 text-sm'
  return (
    <LayoutGroup id={group}>
      <div role="group" aria-label={ariaLabel} className="inline-flex rounded-xl bg-default p-1">
        {options.map((o) => {
          const active = o.value === value
          return (
            <button
              key={o.value}
              type="button"
              aria-pressed={active}
              onClick={() => onChange(o.value)}
              className={`press relative rounded-[10px] font-medium outline-none focus-visible:ring-2 focus-visible:ring-focus ${pad} ${
                active ? 'text-foreground' : 'text-muted hover:text-foreground'
              } transition-[color] duration-[var(--duration-quick)]`}
            >
              {active && (
                <motion.span
                  layoutId="seg-pill"
                  transition={spring.layout}
                  className="absolute inset-0 rounded-[10px] bg-surface shadow-[0_1px_2px_oklch(0_0_0/0.08),0_2px_8px_-2px_oklch(0_0_0/0.08)]"
                />
              )}
              <span className="relative inline-flex items-center gap-1.5">
                {o.label}
                {o.count != null && (
                  <span className="tabular rounded-full bg-default px-1.5 text-[11px] leading-4 text-muted">{o.count}</span>
                )}
              </span>
            </button>
          )
        })}
      </div>
    </LayoutGroup>
  )
}

/** 细进度条：宽度弹簧过渡，同步中叠加流光 */
export function ProgressLine({ value, tone = 'accent', active }: { value: number; tone?: 'accent' | 'danger' | 'success'; active?: boolean }) {
  const color = { accent: 'bg-accent', danger: 'bg-danger', success: 'bg-success' }[tone]
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-default" role="progressbar" aria-valuenow={Math.round(value)} aria-valuemin={0} aria-valuemax={100}>
      <motion.div
        className={`relative h-full rounded-full ${color}`}
        initial={false}
        animate={{ width: `${Math.max(2, value)}%` }}
        transition={spring.smooth}
      >
        {active && <div className="shimmer absolute inset-0 rounded-full" />}
      </motion.div>
    </div>
  )
}

/** 呼吸状态点 */
export function LiveDot({ tone = 'success', pulse = true }: { tone?: 'success' | 'accent' | 'danger' | 'warning' | 'muted'; pulse?: boolean }) {
  const color = { success: 'bg-success', accent: 'bg-accent', danger: 'bg-danger', warning: 'bg-warning', muted: 'bg-muted' }[tone]
  return (
    <span className="relative inline-flex size-2">
      {pulse && <span className={`pulse-ring absolute inset-0 rounded-full ${color}`} />}
      <span className={`relative inline-flex size-2 rounded-full ${color}`} />
    </span>
  )
}
