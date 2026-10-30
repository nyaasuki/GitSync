import { Check, type Tag } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { spring } from '../lib/motion'

/** 可切换的选项按钮：选中时填充强调色，勾号弹入 */
export function OptionChip({ label, icon: Icon, selected, disabled, badge, size = 'md', onToggle }: {
  label: string
  icon: typeof Tag
  selected: boolean
  disabled?: boolean
  badge?: string
  size?: 'sm' | 'md'
  onToggle: () => void
}) {
  const iconSize = size === 'sm' ? 'size-3.5' : 'size-4'
  return (
    <button
      type="button"
      aria-pressed={selected}
      disabled={disabled}
      onClick={onToggle}
      title={badge}
      className={`press inline-flex items-center gap-1.5 rounded-full border font-medium ${size === 'sm' ? 'h-7 px-2.5 text-xs' : 'h-9 px-3.5 text-sm'} outline-none transition-[background-color,border-color,color] duration-[var(--duration-quick)] focus-visible:ring-2 focus-visible:ring-focus disabled:cursor-not-allowed disabled:opacity-45 ${
        selected
          ? 'border-transparent bg-accent text-accent-foreground'
          : 'border-border bg-transparent text-foreground hover:bg-default'
      }`}
    >
      <AnimatePresence initial={false} mode="popLayout">
        <motion.span
          key={selected ? 'on' : 'off'}
          initial={{ scale: 0.4, opacity: 0, rotate: -45 }}
          animate={{ scale: 1, opacity: 1, rotate: 0 }}
          exit={{ scale: 0.4, opacity: 0 }}
          transition={spring.bouncy}
          className="grid"
        >
          {selected ? <Check className={iconSize} strokeWidth={2.5} /> : <Icon className={`${iconSize} text-muted`} />}
        </motion.span>
      </AnimatePresence>
      {label}
      {badge && <span className="rounded-full bg-default px-1.5 py-px text-[10px] font-normal text-muted">{badge}</span>}
    </button>
  )
}
