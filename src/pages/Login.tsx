import { Button, Input, Label, Switch, TextField, type useTheme } from '@heroui/react'
import { ArrowRight, CircleAlert, CircleCheck, Eye, EyeOff, KeyRound, LoaderCircle, Monitor, Moon, Sun } from 'lucide-react'
import { AnimatePresence, motion, useAnimate } from 'motion/react'
import { useEffect, useRef, useState } from 'react'
import { LogoMark, SourceIcon } from '../components/Brand'
import { Segmented, TextSwap } from '../components/motion-primitives'
import { api, ApiError } from '../lib/api'
import { useAuth } from '../lib/auth-context'
import { easeApple, spring } from '../lib/motion'
import type { InstanceInfo } from '../lib/types'

type Status = 'idle' | 'loading' | 'success'
type ThemeApi = ReturnType<typeof useTheme>

export function Login({ theme }: { theme: ThemeApi }) {
  const { login } = useAuth()
  const [scope, animate] = useAnimate<HTMLDivElement>()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [remember, setRemember] = useState(true)
  const [reveal, setReveal] = useState(false)
  const [capsLock, setCapsLock] = useState(false)
  const [status, setStatus] = useState<Status>('idle')
  const [error, setError] = useState<string | null>(null)
  const [lockedUntil, setLockedUntil] = useState(0)
  const [now, setNow] = useState(() => Date.now())
  const [instance, setInstance] = useState<InstanceInfo | null>(null)
  const [showHelp, setShowHelp] = useState(false)
  const passwordRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    api.instanceInfo().then(setInstance, () => {})
  }, [])

  // 锁定期间每秒刷新倒计时
  const locked = lockedUntil > now
  useEffect(() => {
    if (lockedUntil <= Date.now()) return
    const t = setInterval(() => {
      const n = Date.now()
      setNow(n)
      if (n >= lockedUntil) {
        clearInterval(t)
        setError(null)
      }
    }, 1000)
    return () => clearInterval(t)
  }, [lockedUntil])

  const canSubmit = username.trim() !== '' && password !== '' && status === 'idle' && !locked

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!canSubmit) return
    setStatus('loading')
    setError(null)
    try {
      await login(username, password, remember)
      // 会话已生效，页面在退场动画的延迟里展示「欢迎回来」
      setStatus('success')
    } catch (err) {
      setStatus('idle')
      // 剩余次数与锁定时长都以服务端为准（按 IP + 用户名计数，刷新页面也不会重置）
      if (err instanceof ApiError && err.status === 429) {
        const secs = Number(err.data.retryAfter) || 30
        setLockedUntil(Date.now() + secs * 1000)
        setNow(Date.now())
        setError(err.message)
      } else if (err instanceof ApiError && err.status === 401) {
        const left = Number(err.data.remaining)
        setError(Number.isFinite(left) ? `${err.message}（还可尝试 ${left} 次）` : err.message)
      } else {
        setError(err instanceof ApiError ? err.message : '无法连接到服务器')
      }
      setPassword('')
      // 提交时输入框被禁用会丢失焦点，失败后把焦点放回密码框方便重输
      requestAnimationFrame(() => passwordRef.current?.focus())
      // 输错时卡片左右轻晃，像 macOS 登录窗口那样
      animate(scope.current, { x: [0, -10, 9, -6, 4, -2, 0] }, { duration: 0.45, ease: 'easeOut' })
    }
  }

  const onKey = (e: React.KeyboardEvent) => setCapsLock(e.getModifierState('CapsLock'))
  const remaining = Math.ceil((lockedUntil - now) / 1000)

  const buttonLabel = {
    idle: locked ? (
      <>{remaining} 秒后可重试</>
    ) : (
      <>
        登录
        <ArrowRight className="size-4" />
      </>
    ),
    loading: (
      <>
        <LoaderCircle className="size-4 animate-spin" />
        验证中…
      </>
    ),
    success: (
      <>
        <CircleCheck className="size-4" />
        欢迎回来
      </>
    ),
  }[status]

  return (
    <motion.div
      className="relative grid min-h-dvh place-items-center overflow-hidden bg-background px-4 py-10"
      exit={{ opacity: 0, transition: { duration: 0.35, delay: 0.55, ease: easeApple } }}
    >
      <SyncStreams />

      <div className="absolute top-4 right-4 z-10">
        <Segmented
          size="sm"
          ariaLabel="外观"
          value={theme.theme as 'light' | 'dark' | 'system'}
          onChange={theme.setTheme}
          options={[
            { value: 'light', label: <Sun className="size-3.5" aria-label="浅色" /> },
            { value: 'system', label: <Monitor className="size-3.5" aria-label="跟随系统" /> },
            { value: 'dark', label: <Moon className="size-3.5" aria-label="深色" /> },
          ]}
        />
      </div>

      <motion.div
        initial={{ opacity: 0, y: 24, scale: 0.97, filter: 'blur(10px)' }}
        // 动画结束后移除 filter：残留的 filter 会让内部玻璃的 backdrop-filter 失效
        animate={{ opacity: 1, y: 0, scale: 1, filter: 'blur(0px)', transitionEnd: { filter: 'none' } }}
        exit={{ opacity: 0, scale: 0.96, filter: 'blur(8px)', transition: { duration: 0.35, delay: 0.5, ease: easeApple } }}
        transition={{ duration: 0.7, ease: easeApple }}
        className="relative z-10 w-full max-w-[380px]"
      >
        <div ref={scope} className="glass rounded-[28px] p-8">
          <div className="mb-7 flex flex-col items-center text-center">
            <motion.div
              initial={{ scale: 0.6, rotate: -20, opacity: 0 }}
              animate={{ scale: 1, rotate: 0, opacity: 1 }}
              transition={{ ...spring.bouncy, delay: 0.15 }}
              className="mb-4 grid size-14 place-items-center rounded-[18px] bg-foreground text-background shadow-[var(--shadow-lift)]"
            >
              <LogoMark className="size-7" />
            </motion.div>
            <h1 className="text-[22px] font-semibold tracking-tight">登录 {instance?.name ?? 'GitSync'}</h1>
            <p className="mt-1 text-sm text-muted">使用此实例的管理员账号继续</p>
          </div>

          <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
            <TextField value={username} onChange={setUsername} autoFocus isDisabled={status !== 'idle'} name="username">
              <Label>用户名</Label>
              <Input autoComplete="username" onKeyDown={onKey} />
            </TextField>

            <TextField
              value={password}
              onChange={setPassword}
              type={reveal ? 'text' : 'password'}
              isDisabled={status !== 'idle'}
              name="password"
            >
              <Label>密码</Label>
              <div className="relative">
                <Input ref={passwordRef} autoComplete="current-password" className="w-full pr-10" onKeyDown={onKey} onKeyUp={onKey} />
                <button
                  type="button"
                  aria-label={reveal ? '隐藏密码' : '显示密码'}
                  onClick={() => setReveal((r) => !r)}
                  className="press absolute top-1/2 right-2 grid size-7 -translate-y-1/2 place-items-center rounded-lg text-muted outline-none hover:bg-default focus-visible:ring-2 focus-visible:ring-focus"
                >
                  <AnimatePresence mode="popLayout" initial={false}>
                    <motion.span
                      key={String(reveal)}
                      initial={{ opacity: 0, scale: 0.6, rotate: -30 }}
                      animate={{ opacity: 1, scale: 1, rotate: 0 }}
                      exit={{ opacity: 0, scale: 0.6, rotate: 30 }}
                      transition={spring.snappy}
                      className="grid"
                    >
                      {reveal ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                    </motion.span>
                  </AnimatePresence>
                </button>
              </div>
            </TextField>

            {/* 大写锁定 / 错误提示：高度弹性展开，不会让布局跳动 */}
            <AnimatePresence initial={false} mode="popLayout">
              {(error || capsLock) && (
                <motion.div
                  key={error ?? 'caps'}
                  initial={{ opacity: 0, height: 0, y: -4 }}
                  animate={{ opacity: 1, height: 'auto', y: 0 }}
                  exit={{ opacity: 0, height: 0 }}
                  transition={spring.smooth}
                  role={error ? 'alert' : 'status'}
                  className="overflow-hidden"
                >
                  <p
                    className={`flex items-center gap-2 rounded-xl px-3 py-2 text-xs ${
                      error ? 'bg-danger-soft text-danger-soft-foreground' : 'bg-warning-soft text-warning-soft-foreground'
                    }`}
                  >
                    <CircleAlert className="size-3.5 shrink-0" />
                    {error ?? '已开启大写锁定'}
                  </p>
                </motion.div>
              )}
            </AnimatePresence>

            <Switch isSelected={remember} onChange={setRemember} size="sm" className="flex-row items-center gap-2" isDisabled={status !== 'idle'}>
              <Switch.Control>
                <Switch.Thumb />
              </Switch.Control>
              <Switch.Content>
                <Label className="text-sm">保持登录 30 天</Label>
              </Switch.Content>
            </Switch>

            <Button
              type="submit"
              fullWidth
              size="lg"
              isDisabled={!canSubmit && status === 'idle'}
              className={`press mt-1 transition-[background-color] duration-[var(--duration-base)] ${status === 'success' ? 'bg-success text-success-foreground' : ''}`}
            >
              <TextSwap id={locked ? `locked-${remaining}` : status}>{buttonLabel}</TextSwap>
            </Button>
          </form>

          <div className="mt-6 border-t border-separator pt-4 text-center">
            <button
              type="button"
              onClick={() => setShowHelp((s) => !s)}
              aria-expanded={showHelp}
              className="text-xs text-muted outline-none hover:text-foreground focus-visible:underline"
            >
              忘记密码？
            </button>
            <AnimatePresence initial={false}>
              {showHelp && (
                <motion.div
                  initial={{ opacity: 0, height: 0 }}
                  animate={{ opacity: 1, height: 'auto' }}
                  exit={{ opacity: 0, height: 0 }}
                  transition={spring.smooth}
                  className="overflow-hidden"
                >
                  <div className="mt-3 rounded-xl bg-default/60 p-3 text-left text-xs text-muted">
                    <p className="mb-2 flex items-center gap-1.5 text-foreground">
                      <KeyRound className="size-3.5" />
                      单租户实例没有自助找回
                    </p>
                    在部署 GitSync 的服务器上执行以下命令重置管理员密码：
                    <code className="mt-2 block rounded-lg bg-background px-2.5 py-1.5 font-mono text-[11px] text-foreground">
                      gitsync admin reset-password
                    </code>
                  </div>
                </motion.div>
              )}
            </AnimatePresence>
          </div>
        </div>

        <p className="mt-5 flex items-center justify-center gap-1.5 text-xs text-muted">
          <SourceIcon kind="github" className="size-3" />
          <span>GitHub</span>
          <ArrowRight className="size-3" />
          <SourceIcon kind="gitlab" className="size-3" />
          <span>{instance?.gitlabHost ?? '…'}</span>
          <span className="mx-1">·</span>
          <span>{instance?.version}</span>
        </p>
      </motion.div>
    </motion.div>
  )
}

/** 背景：从左到右缓慢流动的同步线，光点沿线移动；液态玻璃卡片压在上面 */
function SyncStreams() {
  const lines = [
    { y0: 120, y1: 300, mid: -60, dur: 9 },
    { y0: 220, y1: 380, mid: -20, dur: 11 },
    { y0: 340, y1: 420, mid: 10, dur: 8 },
    { y0: 470, y1: 470, mid: 0, dur: 10 },
    { y0: 600, y1: 520, mid: -10, dur: 12 },
    { y0: 720, y1: 580, mid: 30, dur: 9.5 },
    { y0: 820, y1: 650, mid: 60, dur: 13 },
  ]
  return (
    <svg
      aria-hidden
      viewBox="0 0 1440 900"
      preserveAspectRatio="xMidYMid slice"
      className="pointer-events-none absolute inset-0 size-full text-foreground"
    >
      {lines.map((l, i) => {
        const d = `M-40 ${l.y0} C 380 ${l.y0}, 520 ${450 + l.mid}, 720 ${450 + l.mid * 0.4} S 1060 ${l.y1}, 1480 ${l.y1}`
        return (
          <g key={i}>
            <motion.path
              d={d}
              fill="none"
              stroke="currentColor"
              strokeOpacity={0.09}
              strokeWidth={1}
              initial={{ pathLength: 0 }}
              animate={{ pathLength: 1 }}
              transition={{ duration: 1.6, delay: 0.1 + i * 0.08, ease: easeApple }}
            />
            {/* 光点：沿路径移动的短虚线段 */}
            <path
              d={d}
              fill="none"
              stroke="currentColor"
              strokeOpacity={0.55}
              strokeWidth={2}
              strokeLinecap="round"
              pathLength={1000}
              strokeDasharray="14 986"
              className="stream-packet"
              style={{ animationDuration: `${l.dur}s`, animationDelay: `${-i * 1.7}s` }}
            />
          </g>
        )
      })}
    </svg>
  )
}
