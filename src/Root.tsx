import { useTheme } from '@heroui/react'
import { LoaderCircle } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import App from './App'
import { useAuth } from './lib/auth-context'
import { StoreProvider } from './lib/store'
import { Login } from './pages/Login'

/** 根据会话在登录页与仪表盘之间切换；主题在这里统一管理 */
export function Root() {
  const theme = useTheme('system')
  const { session, checking, offline } = useAuth()
  // 等 /api/auth/me 返回再决定显示哪一页，避免已登录用户先闪一下登录页
  if (checking) {
    return (
      <div className="grid min-h-dvh place-items-center bg-background">
        <AnimatePresence>
          {offline && (
            <motion.p
              initial={{ opacity: 0, y: 6, filter: 'blur(4px)' }}
              animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
              className="flex items-center gap-2 text-sm text-muted"
            >
              <LoaderCircle className="size-4 animate-spin" />
              正在连接服务器…
            </motion.p>
          )}
        </AnimatePresence>
      </div>
    )
  }

  return (
    <AnimatePresence mode="wait">
      {session ? (
        // 只做透明度过渡：transform/filter 会让内部的 fixed、sticky 元素失效
        <motion.div
          key="app"
          className="min-h-full"
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          exit={{ opacity: 0, transition: { duration: 0.2 } }}
          transition={{ duration: 0.45 }}
        >
          <StoreProvider>
            <App theme={theme} />
          </StoreProvider>
        </motion.div>
      ) : (
        <Login key="login" theme={theme} />
      )}
    </AnimatePresence>
  )
}
