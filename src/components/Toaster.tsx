import { AnimatePresence, motion } from 'motion/react'
import { CircleAlert, CircleCheck, Info, X } from 'lucide-react'
import { useCallback, useMemo, useState, type ReactNode } from 'react'
import { spring } from '../lib/motion'
import { ToastContext, type ToastApi, type ToastItem } from './toast-context'

const icons = {
  success: <CircleCheck className="size-[18px] text-success" />,
  danger: <CircleAlert className="size-[18px] text-danger" />,
  info: <Info className="size-[18px] text-accent" />,
}

let seq = 0

export function ToasterProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<ToastItem[]>([])

  const dismiss = useCallback((id: number) => setItems((xs) => xs.filter((x) => x.id !== id)), [])

  const api = useMemo<ToastApi>(
    () => ({
      push: (t) => {
        const id = ++seq
        setItems((xs) => [...xs.slice(-3), { ...t, id }])
        setTimeout(() => dismiss(id), 4200)
      },
    }),
    [dismiss],
  )

  return (
    <ToastContext value={api}>
      {children}
      <div className="pointer-events-none fixed right-4 bottom-24 z-50 flex w-[min(20rem,calc(100vw-2rem))] md:right-5 md:bottom-5 flex-col items-end gap-2" aria-live="polite">
        <AnimatePresence initial={false} mode="popLayout">
          {items.map((t) => (
            <motion.div
              key={t.id}
              layout
              // 斜向滑入 + 弹簧落位（transitions.dev 的 notification 手法）
              initial={{ opacity: 0, x: 24, y: 16, scale: 0.92, filter: 'blur(4px)' }}
              animate={{ opacity: 1, x: 0, y: 0, scale: 1, filter: 'blur(0px)' }}
              exit={{ opacity: 0, x: 40, scale: 0.96, transition: { duration: 0.18 } }}
              transition={spring.bouncy}
              className="glass pointer-events-auto flex w-full items-start gap-3 rounded-2xl px-4 py-3 shadow-[var(--shadow-lift)]"
            >
              <div className="mt-0.5">{icons[t.tone]}</div>
              <div className="min-w-0 flex-1">
                <p className="text-sm font-medium">{t.title}</p>
                {t.description && <p className="mt-0.5 text-xs text-muted">{t.description}</p>}
              </div>
              <button
                aria-label="关闭通知"
                onClick={() => dismiss(t.id)}
                className="press -mr-1 rounded-full p-1 text-muted outline-none hover:bg-default focus-visible:ring-2 focus-visible:ring-focus"
              >
                <X className="size-3.5" />
              </button>
            </motion.div>
          ))}
        </AnimatePresence>
      </div>
    </ToastContext>
  )
}

