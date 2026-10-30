import { MotionConfig } from 'motion/react'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { ToasterProvider } from './components/Toaster.tsx'
import './index.css'
import { AuthProvider } from './lib/auth.tsx'
import { Root } from './Root.tsx'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    {/* 系统开启「减少动态效果」时，Motion 自动降级为淡入淡出 */}
    <MotionConfig reducedMotion="user">
      <ToasterProvider>
        <AuthProvider>
          <Root />
        </AuthProvider>
      </ToasterProvider>
    </MotionConfig>
  </StrictMode>,
)
