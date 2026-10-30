import { LogOut, Monitor, Moon, Sun } from 'lucide-react'
import { LayoutGroup, motion } from 'motion/react'
import { useAuth } from '../lib/auth-context'
import { spring } from '../lib/motion'
import { pages, type Page } from '../lib/nav'
import { useStore } from '../lib/store-context'
import { Logo, SourceIcon } from './Brand'
import { LiveDot, Segmented } from './motion-primitives'

type ThemeChoice = 'light' | 'dark' | 'system'

export function Sidebar({ page, onNavigate, theme, onThemeChange }: {
  page: Page
  onNavigate: (p: Page) => void
  theme: string
  onThemeChange: (t: ThemeChoice) => void
}) {
  const { mirrors, settings } = useStore()
  const { session, logout } = useAuth()
  const syncing = mirrors.filter((m) => m.status === 'syncing').length
  const failed = mirrors.filter((m) => m.status === 'failed').length

  return (
    <aside className="glass sticky top-3 m-3 flex h-[calc(100dvh-1.5rem)] w-60 shrink-0 flex-col rounded-3xl p-3 max-md:hidden">
      <div className="flex items-center gap-2.5 px-2 pt-1 pb-5">
        <Logo />
        <div>
          <p className="text-[15px] leading-tight font-semibold tracking-tight">GitSync</p>
          <p className="text-[11px] text-muted">GitHub → GitLab 镜像</p>
        </div>
      </div>

      <LayoutGroup id="nav">
        <nav className="flex flex-col gap-0.5">
          {pages.map(({ id, label, icon: Icon }) => {
            const active = id === page
            const badge = id === 'mirrors' && failed > 0 ? failed : null
            return (
              <button
                key={id}
                onClick={() => onNavigate(id)}
                aria-current={active ? 'page' : undefined}
                className={`press relative flex items-center gap-3 rounded-xl px-3 py-2 text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-focus ${
                  active ? 'text-foreground' : 'text-muted hover:text-foreground'
                } transition-[color] duration-[var(--duration-quick)]`}
              >
                {active && (
                  <motion.span
                    layoutId="nav-pill"
                    transition={spring.layout}
                    className="absolute inset-0 rounded-xl bg-surface shadow-[var(--shadow-soft)]"
                  />
                )}
                <Icon className={`relative size-[18px] ${active ? 'text-accent' : ''}`} strokeWidth={active ? 2.2 : 1.8} />
                <span className="relative flex-1 text-left">{label}</span>
                {badge != null && (
                  <motion.span
                    key={badge}
                    initial={{ scale: 0.4, opacity: 0 }}
                    animate={{ scale: 1, opacity: 1 }}
                    transition={spring.bouncy}
                    className="tabular relative grid h-5 min-w-5 place-items-center rounded-full bg-danger px-1.5 text-[11px] font-semibold text-danger-foreground"
                  >
                    {badge}
                  </motion.span>
                )}
              </button>
            )
          })}
        </nav>
      </LayoutGroup>

      <div className="mt-auto flex flex-col gap-2">
        <div className="rounded-2xl bg-default/60 p-3 text-xs">
          <p className="mb-2 font-medium text-muted">连接配置</p>
          <div className="flex items-center gap-2 py-1">
            <SourceIcon kind="github" className="size-3.5" />
            <span className="flex-1">github.com</span>
            <LiveDot tone="success" pulse={false} />
          </div>
          <div className="flex items-center gap-2 py-1">
            <SourceIcon kind="gitlab" className="size-3.5" />
            <span className="flex-1 truncate">{settings?.gitlabUrl ? settings.gitlabUrl.replace(/^https?:\/\//, '') : '未配置'}</span>
            <LiveDot tone={settings?.gitlabUrl && settings.gitlabToken.set ? 'success' : 'warning'} pulse={false} />
          </div>
          <div className="mt-2 flex items-center gap-2 border-t border-border pt-2 text-muted">
            <LiveDot tone={syncing ? 'accent' : 'muted'} pulse={syncing > 0} />
            <span>{syncing ? `${syncing} 个任务进行中` : '调度器空闲'}</span>
          </div>
        </div>

        {session && (
          <div className="flex items-center gap-2.5 rounded-2xl px-2 py-1.5">
            <span className="grid size-8 shrink-0 place-items-center rounded-full bg-foreground text-xs font-semibold text-background">
              {session.user.username.slice(0, 1).toUpperCase()}
            </span>
            <div className="min-w-0 flex-1 leading-tight">
              <p className="truncate text-sm font-medium">{session.user.displayName}</p>
              <p className="truncate text-[11px] text-muted">{session.user.username} · 单租户</p>
            </div>
            <button
              type="button"
              aria-label="退出登录"
              title="退出登录"
              onClick={logout}
              className="press grid size-8 place-items-center rounded-lg text-muted outline-none hover:bg-default hover:text-foreground focus-visible:ring-2 focus-visible:ring-focus"
            >
              <LogOut className="size-4" />
            </button>
          </div>
        )}

        <div className="flex justify-center">
          <Segmented
            size="sm"
            ariaLabel="外观"
            value={theme as ThemeChoice}
            onChange={onThemeChange}
            options={[
              { value: 'light', label: <Sun className="size-3.5" aria-label="浅色" /> },
              { value: 'system', label: <Monitor className="size-3.5" aria-label="跟随系统" /> },
              { value: 'dark', label: <Moon className="size-3.5" aria-label="深色" /> },
            ]}
          />
        </div>
      </div>
    </aside>
  )
}
