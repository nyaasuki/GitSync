import { Button, Kbd, useOverlayState, type useTheme } from '@heroui/react'
import { CloudOff, Moon, Plus, RefreshCw, Sun } from 'lucide-react'
import { AnimatePresence, LayoutGroup, motion } from 'motion/react'
import { useEffect, useState } from 'react'
import { TextSwap } from './components/motion-primitives'
import { NewMirrorModal } from './components/NewMirrorModal'
import { Sidebar } from './components/Sidebar'
import { pages, type Page } from './lib/nav'
import { spring } from './lib/motion'
import { useStore } from './lib/store-context'
import { Mirrors } from './pages/Mirrors'
import { Overview } from './pages/Overview'
import { Runs } from './pages/Runs'
import { Settings } from './pages/Settings'

const subtitles: Record<Page, string> = {
  overview: '镜像健康度与同步活动一览',
  mirrors: '管理所有 GitHub → GitLab 镜像',
  runs: '每一次同步的结果与日志',
  settings: '连接、调度与同步行为',
}

export default function App({ theme: themeApi }: { theme: ReturnType<typeof useTheme> }) {
  const [page, setPage] = useState<Page>('overview')
  const modal = useOverlayState()
  const { theme, resolvedTheme, setTheme } = themeApi
  const { loaded, loadError, reload, syncAll, mirrors } = useStore()
  const title = pages.find((p) => p.id === page)!.label
  const syncing = mirrors.some((m) => m.status === 'syncing' || m.status === 'queued')

  // 快捷键 N 新建镜像
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement
      const typing = /INPUT|TEXTAREA|SELECT/.test(t.tagName) || t.isContentEditable
      if (e.key.toLowerCase() !== 'n' || e.repeat || e.isComposing || e.metaKey || e.ctrlKey || e.altKey || typing) return
      if (modal.isOpen) return
      e.preventDefault()
      modal.open()
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [modal])

  return (
    <div className="flex min-h-full bg-background">
      <Sidebar page={page} onNavigate={setPage} theme={theme} onThemeChange={setTheme} />

      <main className="min-w-0 flex-1 px-4 pt-3 pb-24 md:pr-6 md:pb-10 md:pl-1">
        {/* 悬浮的液态玻璃工具栏，内容从下方滚过 */}
        <header className="glass sticky top-3 z-30 mb-5 flex flex-wrap items-center gap-4 rounded-3xl py-3 pr-3 pl-5">
          <div className="min-w-0 flex-1 max-sm:basis-full">
            <h1 className="text-[22px] leading-tight font-semibold tracking-tight">
              <TextSwap id={page}>{title}</TextSwap>
            </h1>
            <p className="mt-1 text-sm text-muted">
              <TextSwap id={page}>{subtitles[page]}</TextSwap>
            </p>
          </div>
          <div className="flex items-center gap-2">
            <Button
              isIconOnly
              variant="tertiary"
              aria-label={resolvedTheme === 'dark' ? '切换到浅色' : '切换到深色'}
              onPress={() => setTheme(resolvedTheme === 'dark' ? 'light' : 'dark')}
              className="press md:hidden"
            >
              {resolvedTheme === 'dark' ? <Sun className="size-4" /> : <Moon className="size-4" />}
            </Button>
            <Button variant="tertiary" onPress={syncAll} className="press">
              <RefreshCw className={`size-4 ${syncing ? 'animate-spin' : ''}`} />
              全部同步
            </Button>
            <NewMirrorModal state={modal}>
              <Button className="press">
                <Plus className="size-4" />
                新建镜像
                <Kbd className="ml-1 bg-white/20 text-[11px] text-current max-sm:hidden">N</Kbd>
              </Button>
            </NewMirrorModal>
          </div>
        </header>

        <AnimatePresence mode="wait">
          {!loaded && loadError ? (
            <motion.div
              key="error"
              initial={{ opacity: 0, y: 8 }}
              animate={{ opacity: 1, y: 0 }}
              exit={{ opacity: 0 }}
              className="panel mx-auto flex max-w-md flex-col items-center gap-3 p-8 text-center"
            >
              <CloudOff className="size-8 text-muted" strokeWidth={1.5} />
              <p className="font-semibold">无法加载数据</p>
              <p className="text-sm text-muted">{loadError}。请确认 GitSync 后端正在运行。</p>
              <Button variant="tertiary" onPress={reload}>
                重试
              </Button>
            </motion.div>
          ) : !loaded ? (
            <Skeleton key="skeleton" />
          ) : (
            <motion.div
              key={page}
              initial={{ opacity: 0, y: 10, filter: 'blur(6px)' }}
              // 结束后移除 filter，否则页面内的 fixed 元素会相对这个容器定位
              animate={{ opacity: 1, y: 0, filter: 'blur(0px)', transitionEnd: { filter: 'none', transform: 'none' } }}
              exit={{ opacity: 0, y: -6, filter: 'blur(6px)', transition: { duration: 0.14 } }}
              transition={{ duration: 0.32, ease: [0.32, 0.72, 0, 1] }}
            >
              {page === 'overview' && <Overview onNavigate={setPage} />}
              {page === 'mirrors' && <Mirrors />}
              {page === 'runs' && <Runs />}
              {page === 'settings' && <Settings />}
            </motion.div>
          )}
        </AnimatePresence>
      </main>

      <MobileTabs page={page} onNavigate={setPage} />
    </div>
  )
}

function Skeleton() {
  return (
    <motion.div exit={{ opacity: 0 }} className="grid grid-cols-2 gap-4 xl:grid-cols-4">
      {Array.from({ length: 4 }).map((_, i) => (
        <div key={i} className="panel h-[118px] animate-pulse" style={{ animationDelay: `${i * 80}ms` }} />
      ))}
      <div className="panel col-span-2 h-72 animate-pulse xl:col-span-3" />
      <div className="panel col-span-2 h-72 animate-pulse xl:col-span-1" />
    </motion.div>
  )
}

function MobileTabs({ page, onNavigate }: { page: Page; onNavigate: (p: Page) => void }) {
  return (
    <LayoutGroup id="mobile-tabs">
      <nav className="glass fixed inset-x-4 bottom-4 z-40 flex justify-around rounded-2xl p-1.5 md:hidden">
        {pages.map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            onClick={() => onNavigate(id)}
            aria-current={page === id ? 'page' : undefined}
            className={`press relative flex flex-1 flex-col items-center gap-0.5 rounded-xl py-1.5 text-[11px] ${page === id ? 'text-accent' : 'text-muted'}`}
          >
            {page === id && <motion.span layoutId="mtab" transition={spring.layout} className="absolute inset-0 rounded-xl bg-surface" />}
            <Icon className="relative size-5" />
            <span className="relative">{label}</span>
          </button>
        ))}
      </nav>
    </LayoutGroup>
  )
}
