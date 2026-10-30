import { createContext, use } from 'react'

export type Tone = 'success' | 'danger' | 'info'

export interface ToastItem {
  id: number
  tone: Tone
  title: string
  description?: string
}

export interface ToastApi {
  push: (t: Omit<ToastItem, 'id'>) => void
}

export const ToastContext = createContext<ToastApi | null>(null)

export function useToast() {
  const t = use(ToastContext)
  if (!t) throw new Error('useToast must be used inside <ToasterProvider>')
  return t
}
