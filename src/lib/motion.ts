import type { Transition, Variants } from 'motion/react'

// 统一的弹簧参数：偏「苹果」的手感——快速起步、轻微回弹、无拖尾
export const spring = {
  snappy: { type: 'spring', stiffness: 520, damping: 38, mass: 0.8 },
  smooth: { type: 'spring', stiffness: 300, damping: 32 },
  bouncy: { type: 'spring', stiffness: 420, damping: 22 },
  layout: { type: 'spring', stiffness: 380, damping: 36 },
} satisfies Record<string, Transition>

export const easeApple = [0.32, 0.72, 0, 1] as const

// 带模糊的进入/离开，用于文字切换、页面切换
export const blurSwap: Variants = {
  initial: { opacity: 0, y: 6, filter: 'blur(6px)' },
  animate: { opacity: 1, y: 0, filter: 'blur(0px)' },
  exit: { opacity: 0, y: -6, filter: 'blur(6px)' },
}

export const stagger = (step = 0.05, delay = 0): Variants => ({
  animate: { transition: { staggerChildren: step, delayChildren: delay } },
})

export const riseIn: Variants = {
  initial: { opacity: 0, y: 14, scale: 0.98 },
  animate: { opacity: 1, y: 0, scale: 1, transition: spring.smooth },
}
