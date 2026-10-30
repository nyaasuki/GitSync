import { Button, Description, Input, Label, Modal, TextField, type useOverlayState } from '@heroui/react'
import { ArrowRight, HardDrive, Package, Tag } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useState, type ReactNode } from 'react'
import { ApiError } from '../lib/api'
import { parseRepo, scheduleOptions } from '../lib/format'
import { spring } from '../lib/motion'
import { useStore } from '../lib/store-context'
import { SourceIcon } from './Brand'
import { Segmented, TextSwap } from './motion-primitives'
import { toggleOption, type SyncOpts } from '../lib/sync-options'
import { OptionChip } from './OptionChip'
import { useToast } from './toast-context'


type OverlayState = ReturnType<typeof useOverlayState>

/** children 是触发按钮：交给 Modal 后，关闭时焦点会自动回到它身上 */
export function NewMirrorModal({ state, children }: { state: OverlayState; children: ReactNode }) {
  return (
    <Modal state={state}>
      {children}
      <Modal.Backdrop variant="blur">
        <Modal.Container size="md" placement="center">
          <Modal.Dialog className="rounded-3xl">
            {/* 表单放在对话框内部：关闭时随之卸载，下次打开自动是空表单 */}
            <NewMirrorForm onDone={state.close} />
          </Modal.Dialog>
        </Modal.Container>
      </Modal.Backdrop>
    </Modal>
  )
}

function NewMirrorForm({ onDone }: { onDone: () => void }) {
  const { addMirror, settings, mirrors } = useStore()
  const toast = useToast()
  const [url, setUrl] = useState('')
  const [target, setTarget] = useState('')
  const [schedule, setSchedule] = useState<string>(settings?.defaultSchedule ?? '6h')
  const [opts, setOpts] = useState<SyncOpts>({ syncTags: true, syncLfs: false, syncReleases: false })
  const [submitting, setSubmitting] = useState(false)
  const [serverError, setServerError] = useState<string | null>(null)

  const source = parseRepo(url)
  const group = settings?.defaultGroup ?? 'mirrors'
  const autoTarget = source ? `${group}/${source.split('/')[1]}` : ''
  const finalTarget = target || autoTarget
  const exists = !!source && mirrors.some((m) => m.source === source)
  const error = url && !source ? '无法识别，请输入 owner/repo 或 GitHub 地址' : exists ? '该仓库已在镜像列表中' : undefined

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!source || exists || submitting) return
    setSubmitting(true)
    setServerError(null)
    try {
      await addMirror({ source, target: target.trim() || undefined, schedule, ...opts })
      toast.push({ tone: 'info', title: '已加入同步队列', description: `${source} → ${finalTarget}` })
      onDone()
    } catch (err) {
      setServerError(err instanceof ApiError ? err.message : '创建失败')
      setSubmitting(false)
    }
  }

  return (
              <form onSubmit={submit}>
                <Modal.CloseTrigger />
                <Modal.Header>
                  <Modal.Heading>新建镜像</Modal.Heading>
                  <p className="text-sm text-muted">从 GitHub 拉取并推送到你的 GitLab 服务器</p>
                </Modal.Header>
                <Modal.Body className="flex flex-col gap-4">
                  {/* 实时预览：识别出仓库后，箭头与目标路径弹入 */}
                  <div className="flex items-center gap-2 rounded-2xl bg-default/70 p-3 text-sm">
                    <SourceIcon kind="github" />
                    <TextSwap id={source ?? 'empty'} className="min-w-0 flex-1">
                      <span className={`truncate ${source ? 'font-medium' : 'text-muted'}`}>{source ?? 'owner/repo'}</span>
                    </TextSwap>
                    <motion.span animate={{ x: source ? [0, 4, 0] : 0, opacity: source ? 1 : 0.4 }} transition={{ duration: 0.5 }}>
                      <ArrowRight className="size-4 text-muted" />
                    </motion.span>
                    <SourceIcon kind="gitlab" />
                    <TextSwap id={finalTarget || 'empty'} className="min-w-0 flex-1">
                      <span className={`truncate font-mono text-xs ${finalTarget ? '' : 'text-muted'}`}>{finalTarget || `${group}/…`}</span>
                    </TextSwap>
                  </div>

                  <TextField value={url} onChange={setUrl} isInvalid={!!error} autoFocus>
                    <Label>GitHub 仓库</Label>
                    <Input placeholder="https://github.com/owner/repo 或 owner/repo" />
                    <AnimatePresence mode="wait" initial={false}>
                      <motion.div
                        key={error ?? 'hint'}
                        initial={{ opacity: 0, y: -4 }}
                        animate={{ opacity: 1, y: 0 }}
                        exit={{ opacity: 0, y: 4 }}
                        transition={spring.snappy}
                      >
                        <Description className={error ? 'text-danger' : undefined}>{error ?? '支持 HTTPS / SSH 地址'}</Description>
                      </motion.div>
                    </AnimatePresence>
                  </TextField>

                  <TextField value={target} onChange={setTarget}>
                    <Label>GitLab 目标路径</Label>
                    <Input placeholder={autoTarget || `${group}/repo`} className="font-mono text-sm" />
                    <Description>留空则使用默认分组 {group}</Description>
                  </TextField>

                  <div>
                    <p className="mb-2 text-sm font-medium">同步频率</p>
                    <Segmented
                      ariaLabel="同步频率"
                      value={schedule}
                      onChange={setSchedule}
                      size="sm"
                      options={scheduleOptions.map((o) => ({ value: o.value, label: o.label }))}
                    />
                  </div>

                  <div>
                    <p className="mb-2 text-sm font-medium">同步内容</p>
                    <div className="flex flex-wrap gap-2">
                      {(
                        [
                          { key: 'syncTags', label: 'Tags', icon: Tag },
                          { key: 'syncLfs', label: 'Git LFS', icon: HardDrive },
                          { key: 'syncReleases', label: 'Releases', icon: Package },
                        ] as const
                      ).map((o) => (
                        <OptionChip
                          key={o.key}
                          label={o.label}
                          icon={o.icon}
                          selected={opts[o.key]}
                          onToggle={() => setOpts((x) => toggleOption(x, o.key))}
                        />
                      ))}
                    </div>
                    <AnimatePresence initial={false}>
                      {opts.syncReleases && (
                        <motion.p
                          initial={{ opacity: 0, height: 0 }}
                          animate={{ opacity: 1, height: 'auto' }}
                          exit={{ opacity: 0, height: 0 }}
                          transition={spring.smooth}
                          className="overflow-hidden pt-2 text-xs text-muted"
                        >
                          同步发布说明与附件链接，附件仍从 GitHub 下载。Releases 依赖标签，会同时同步 Tags。
                        </motion.p>
                      )}
                    </AnimatePresence>
                  </div>

                  <AnimatePresence initial={false}>
                    {serverError && (
                      <motion.p
                        role="alert"
                        initial={{ opacity: 0, height: 0 }}
                        animate={{ opacity: 1, height: 'auto' }}
                        exit={{ opacity: 0, height: 0 }}
                        transition={spring.smooth}
                        className="overflow-hidden rounded-xl bg-danger-soft px-3 py-2 text-xs text-danger-soft-foreground"
                      >
                        {serverError}
                      </motion.p>
                    )}
                  </AnimatePresence>
                </Modal.Body>
                <Modal.Footer>
                  <Button variant="tertiary" onPress={onDone}>
                    取消
                  </Button>
                  <Button type="submit" isDisabled={!source || exists || submitting}>
                    <TextSwap id={submitting ? 'busy' : 'idle'}>{submitting ? '创建中…' : '创建并同步'}</TextSwap>
                  </Button>
                </Modal.Footer>
              </form>
  )
}
