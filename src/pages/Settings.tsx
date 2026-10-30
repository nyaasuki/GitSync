import { Button, Description, Input, Label, Switch, TextField } from '@heroui/react'
import { CircleCheck, CircleX, Eye, EyeOff, LoaderCircle, LogOut, Minus, Plug, Plus } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useState, type ReactNode } from 'react'
import { SourceIcon } from '../components/Brand'
import { AnimatedNumber, Segmented, TextSwap } from '../components/motion-primitives'
import { useToast } from '../components/toast-context'
import { api, ApiError } from '../lib/api'
import { useAuth } from '../lib/auth-context'
import { riseIn, spring, stagger } from '../lib/motion'
import { useStore } from '../lib/store-context'
import { scheduleOptions } from '../lib/format'
import type { Settings as S, TokenView } from '../lib/types'

type TestState = 'idle' | 'testing' | 'ok' | 'fail'
type Config = Omit<S, 'gitlabToken' | 'githubToken'>
type TokenKey = 'gitlabToken' | 'githubToken'

const configOf = ({ gitlabToken: _gl, githubToken: _gh, ...rest }: S): Config => rest

export function Settings() {
  const { settings, saveSettings } = useStore()
  const { session, logout } = useAuth()
  const toast = useToast()
  const [draft, setDraft] = useState<Config | null>(settings && configOf(settings))
  // 令牌只写：这里只放用户新输入的值，undefined = 不修改，'' = 移除
  const [tokens, setTokens] = useState<Partial<Record<TokenKey, string>>>({})
  const [test, setTest] = useState<TestState>('idle')
  const [version, setVersion] = useState('')
  const [saving, setSaving] = useState(false)

  if (!draft || !settings) return null

  const tokenEdits = Object.fromEntries(Object.entries(tokens).filter(([, v]) => v !== undefined))
  const dirty = JSON.stringify(draft) !== JSON.stringify(configOf(settings)) || Object.keys(tokenEdits).length > 0
  const set = <K extends keyof Config>(k: K, v: Config[K]) => setDraft({ ...draft, [k]: v })
  const setToken = (k: TokenKey, v: string | undefined) => setTokens((t) => ({ ...t, [k]: v }))

  const runTest = async () => {
    setTest('testing')
    try {
      // 用表单里尚未保存的地址和令牌测试，方便先测后存
      const r = await api.testConnection(draft.gitlabUrl, tokens.gitlabToken)
      setVersion(r.version ?? '')
      setTest(r.ok ? 'ok' : 'fail')
      if (!r.ok) toast.push({ tone: 'danger', title: '无法连接 GitLab', description: r.error })
    } catch (err) {
      setTest('fail')
      toast.push({ tone: 'danger', title: err instanceof ApiError ? err.message : '测试失败' })
    }
    setTimeout(() => setTest('idle'), 2800)
  }

  const save = async () => {
    setSaving(true)
    try {
      await saveSettings({ ...draft, ...tokenEdits })
      setTokens({})
      toast.push({ tone: 'success', title: '设置已保存' })
    } catch (err) {
      toast.push({ tone: 'danger', title: err instanceof ApiError ? err.message : '保存失败' })
    }
    setSaving(false)
  }

  const revert = () => {
    setDraft(configOf(settings))
    setTokens({})
  }

  const testLabel: Record<TestState, ReactNode> = {
    idle: <><Plug className="size-4" />测试连接</>,
    testing: <><LoaderCircle className="size-4 animate-spin" />连接中…</>,
    ok: <><CircleCheck className="size-4" />GitLab {version}</>,
    fail: <><CircleX className="size-4" />连接失败</>,
  }

  return (
    <motion.div variants={stagger(0.06)} initial="initial" animate="animate" className="mx-auto flex max-w-3xl flex-col gap-4 pb-24">
      <Section icon={<SourceIcon kind="gitlab" className="size-5" />} title="GitLab 服务器" desc="镜像推送的目标实例">
        <TextField value={draft.gitlabUrl} onChange={(v) => set('gitlabUrl', v)}>
          <Label>服务器地址</Label>
          <Input placeholder="https://gitlab.example.com" />
        </TextField>
        <Secret
          label="Personal Access Token"
          hint="需要 api、write_repository 权限"
          saved={settings.gitlabToken}
          value={tokens.gitlabToken}
          onChange={(v) => setToken('gitlabToken', v)}
        />
        <TextField value={draft.defaultGroup} onChange={(v) => set('defaultGroup', v)}>
          <Label>默认分组</Label>
          <Input className="font-mono text-sm" />
          <Description>新建镜像时的默认命名空间</Description>
        </TextField>
        <div>
          <Button
            variant={test === 'ok' ? 'secondary' : test === 'fail' ? 'danger-soft' : 'tertiary'}
            onPress={runTest}
            isDisabled={test === 'testing'}
            className={`press transition-[background-color,color] duration-[var(--duration-base)] ${test === 'ok' ? 'text-success' : ''}`}
          >
            <TextSwap id={test}>{testLabel[test]}</TextSwap>
          </Button>
        </div>
      </Section>

      <Section icon={<SourceIcon kind="github" className="size-5" />} title="GitHub" desc="用于拉取私有仓库并提升 API 速率限制">
        <Secret
          label="Access Token"
          hint="公开仓库可不填；私有仓库需要 contents:read"
          saved={settings.githubToken}
          value={tokens.githubToken}
          onChange={(v) => setToken('githubToken', v)}
        />
      </Section>

      <Section title="调度" desc="控制同步任务的并发与默认频率">
        <div className="flex items-center justify-between">
          <div>
            <p className="text-sm font-medium">最大并发</p>
            <p className="text-xs text-muted">同时进行的同步任务数</p>
          </div>
          <div className="flex items-center gap-1 rounded-xl bg-default p-1">
            <Button isIconOnly size="sm" variant="ghost" aria-label="减少" isDisabled={draft.concurrency <= 1} onPress={() => set('concurrency', draft.concurrency - 1)}>
              <Minus className="size-4" />
            </Button>
            <span className="w-8 text-center text-lg font-semibold">
              <AnimatedNumber value={draft.concurrency} />
            </span>
            <Button isIconOnly size="sm" variant="ghost" aria-label="增加" isDisabled={draft.concurrency >= 10} onPress={() => set('concurrency', draft.concurrency + 1)}>
              <Plus className="size-4" />
            </Button>
          </div>
        </div>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <p className="text-sm font-medium">默认频率</p>
            <p className="text-xs text-muted">新镜像使用的同步周期</p>
          </div>
          <Segmented
            size="sm"
            ariaLabel="默认频率"
            value={draft.defaultSchedule}
            onChange={(v) => set('defaultSchedule', v)}
            options={scheduleOptions.map((o) => ({ value: o.value, label: o.label }))}
          />
        </div>
      </Section>

      <Section title="账户" desc="单租户实例只有一个管理员账号">
        <div className="flex items-center gap-3">
          <span className="grid size-10 place-items-center rounded-full bg-foreground text-sm font-semibold text-background">
            {session?.user.username.slice(0, 1).toUpperCase()}
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-sm font-medium">{session?.user.displayName}</p>
            <p className="text-xs text-muted">
              {session?.user.username} · 会话到期 {session ? new Date(session.expiresAt).toLocaleDateString('zh-CN') : '—'}
            </p>
          </div>
          <Button variant="danger-soft" size="sm" onPress={logout}>
            <LogOut className="size-3.5" />
            退出登录
          </Button>
        </div>
      </Section>

      <Section title="行为">
        <Toggle label="自动创建 GitLab 项目" desc="目标项目不存在时自动创建" value={draft.autoCreateProject} onChange={(v) => set('autoCreateProject', v)} />
        {/* 以下两项后端尚未实现，先禁用，避免误以为已生效 */}
        <Toggle label="保护默认分支" desc="即将支持：推送后在 GitLab 上设置分支保护" value={draft.protectDefaultBranch} onChange={(v) => set('protectDefaultBranch', v)} disabled />
        <Toggle label="失败通知" desc="即将支持：同步失败时发送邮件通知" value={draft.notifyOnFailure} onChange={(v) => set('notifyOnFailure', v)} disabled />
      </Section>

      {/* 有改动时，保存栏从底部弹起 */}
      <AnimatePresence>
        {dirty && (
          <motion.div
            initial={{ y: 80, opacity: 0, scale: 0.96 }}
            animate={{ y: 0, opacity: 1, scale: 1 }}
            exit={{ y: 80, opacity: 0, scale: 0.96 }}
            transition={spring.bouncy}
            className="glass fixed bottom-24 left-1/2 md:bottom-6 z-40 flex -translate-x-1/2 items-center gap-4 rounded-2xl py-2 pr-2 pl-5 shadow-[var(--shadow-lift)] md:ml-[8.25rem]"
          >
            <span className="text-sm">有未保存的更改</span>
            <Button size="sm" variant="ghost" onPress={revert}>
              还原
            </Button>
            <Button size="sm" onPress={save} isDisabled={saving}>
              <TextSwap id={saving ? 's' : 'i'}>{saving ? '保存中…' : '保存'}</TextSwap>
            </Button>
          </motion.div>
        )}
      </AnimatePresence>
    </motion.div>
  )
}

function Section({ icon, title, desc, children }: { icon?: ReactNode; title: string; desc?: string; children: ReactNode }) {
  return (
    <motion.section variants={riseIn} className="panel p-5">
      <header className="mb-4 flex items-center gap-3">
        {icon && <span className="grid size-9 place-items-center rounded-xl bg-default">{icon}</span>}
        <div>
          <h2 className="font-semibold">{title}</h2>
          {desc && <p className="text-xs text-muted">{desc}</p>}
        </div>
      </header>
      <div className="flex flex-col gap-4">{children}</div>
    </motion.section>
  )
}

function Secret({ label, hint, saved, value, onChange }: {
  label: string
  hint: string
  saved: TokenView
  /** undefined = 未修改 */
  value: string | undefined
  onChange: (v: string | undefined) => void
}) {
  const [show, setShow] = useState(false)
  const removing = value === '' && saved.set
  return (
    <TextField value={value ?? ''} onChange={(v) => onChange(v === '' ? undefined : v)} type={show ? 'text' : 'password'}>
      <Label>{label}</Label>
      <div className="relative">
        <Input
          className="w-full pr-10 font-mono text-sm"
          autoComplete="off"
          placeholder={removing ? '保存后将移除' : saved.set ? `已配置（${saved.hint}），留空保持不变` : '未配置'}
        />
        <button
          type="button"
          aria-label={show ? '隐藏' : '显示'}
          onClick={() => setShow((s) => !s)}
          className="press absolute top-1/2 right-2 grid size-7 -translate-y-1/2 place-items-center rounded-lg text-muted hover:bg-default"
        >
          <AnimatePresence mode="popLayout" initial={false}>
            <motion.span
              key={String(show)}
              initial={{ opacity: 0, scale: 0.6, rotate: -30 }}
              animate={{ opacity: 1, scale: 1, rotate: 0 }}
              exit={{ opacity: 0, scale: 0.6, rotate: 30 }}
              transition={spring.snappy}
            >
              {show ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
            </motion.span>
          </AnimatePresence>
        </button>
      </div>
      <Description className="flex items-center gap-2">
        {hint}
        {saved.set && !removing && value === undefined && (
          <button type="button" onClick={() => onChange('')} className="text-danger hover:underline">
            移除
          </button>
        )}
        {removing && (
          <button type="button" onClick={() => onChange(undefined)} className="hover:underline">
            撤销移除
          </button>
        )}
      </Description>
    </TextField>
  )
}

function Toggle({ label, desc, value, onChange, disabled }: { label: string; desc: string; value: boolean; onChange: (v: boolean) => void; disabled?: boolean }) {
  return (
    <Switch isSelected={value} onChange={onChange} isDisabled={disabled} className="flex w-full flex-row-reverse items-center justify-between gap-4">
      <Switch.Control>
        <Switch.Thumb />
      </Switch.Control>
      <Switch.Content className="flex flex-col items-start gap-0.5">
        <Label>{label}</Label>
        <Description>{desc}</Description>
      </Switch.Content>
    </Switch>
  )
}
