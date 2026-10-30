import { useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { useToast } from '../components/toast-context'
import { api, ApiError, subscribeEvents, type ServerEvent } from './api'
import { StoreContext, type State, type Store } from './store-context'
import type { Mirror, SyncRun } from './types'

const RUN_LIMIT = 100

const upsert = (list: Mirror[], m: Mirror) =>
  list.some((x) => x.id === m.id) ? list.map((x) => (x.id === m.id ? m : x)) : [m, ...list]

export function StoreProvider({ children }: { children: ReactNode }) {
  const toast = useToast()
  const [state, setState] = useState<State>({ loaded: false, loadError: null, mirrors: [], runs: [], hourly: [], settings: null })
  const [now, setNow] = useState(() => Date.now())

  const load = useCallback(async () => {
    try {
      const [mirrors, runs, hourly, settings] = await Promise.all([
        api.listMirrors(),
        api.listRuns(RUN_LIMIT),
        api.hourlyStats(),
        api.getSettings(),
      ])
      setState({ loaded: true, loadError: null, mirrors, runs, hourly, settings })
    } catch (err) {
      setState((s) => ({ ...s, loadError: err instanceof ApiError ? err.message : '加载失败' }))
    }
  }, [])

  useEffect(() => {
    // 首屏从后端拉数据，属于与外部系统同步，setState 发生在请求返回之后
    // oxlint-disable-next-line react/set-state-in-effect
    load()
    const t = setInterval(() => setNow(Date.now()), 30_000)
    return () => clearInterval(t)
  }, [load])

  // 实时状态来自服务端推送；断线重连后重新拉全量，补上断线期间错过的变化
  useEffect(() => {
    const onRun = (run: SyncRun) => {
      setState((s) => ({ ...s, runs: [run, ...s.runs.filter((r) => r.id !== run.id)].slice(0, RUN_LIMIT) }))
      api.hourlyStats().then((hourly) => setState((s) => ({ ...s, hourly })), () => {})
      const name = run.source.split('/')[1] ?? run.source
      if (run.result === 'success') {
        // 定时任务成功太频繁，只提示手动触发的
        if (run.trigger !== 'schedule') {
          toast.push({ tone: 'success', title: `${name} 同步完成`, description: `更新 ${run.refsUpdated} 个引用 · ${Math.round(run.durationMs / 1000)} 秒` })
        }
      } else {
        const reason = (run.log ?? []).findLast((l) => l.startsWith('✗'))?.slice(2)
        toast.push({ tone: 'danger', title: `${name} 同步失败`, description: reason })
      }
    }
    const onEvent = (e: ServerEvent) => {
      switch (e.type) {
        case 'mirror':
          return setState((s) => ({ ...s, mirrors: upsert(s.mirrors, e.data) }))
        case 'mirror.removed':
          return setState((s) => ({ ...s, mirrors: s.mirrors.filter((m) => m.id !== e.data.id) }))
        case 'run':
          return onRun(e.data)
      }
    }
    return subscribeEvents(onEvent, load)
  }, [load, toast])

  const store = useMemo<Store>(() => {
    // 操作类请求：成功后用返回的镜像更新本地，失败弹通知
    const act = async (fn: () => Promise<Mirror | void>) => {
      try {
        const m = await fn()
        if (m) setState((s) => ({ ...s, mirrors: upsert(s.mirrors, m) }))
      } catch (err) {
        toast.push({ tone: 'danger', title: err instanceof ApiError ? err.message : '操作失败' })
      }
    }
    return {
      ...state,
      now,
      reload: load,
      syncNow: (id) => act(() => api.syncMirror(id)),
      syncAll: () =>
        act(async () => {
          const { queued } = await api.syncAll()
          toast.push({ tone: 'info', title: queued ? `已将 ${queued} 个镜像加入队列` : '没有可同步的镜像' })
        }),
      setPaused: (id, paused) => act(() => api.updateMirror(id, { enabled: !paused })),
      updateMirror: (id, patch) => act(() => api.updateMirror(id, patch)),
      removeMirror: (id) =>
        act(async () => {
          await api.deleteMirror(id)
          setState((s) => ({ ...s, mirrors: s.mirrors.filter((m) => m.id !== id) }))
        }),
      addMirror: async (input) => {
        const m = await api.createMirror(input)
        setState((s) => ({ ...s, mirrors: upsert(s.mirrors, m) }))
      },
      saveSettings: async (input) => {
        const settings = await api.saveSettings(input)
        setState((s) => ({ ...s, settings }))
      },
    }
  }, [state, now, load, toast])

  return <StoreContext value={store}>{children}</StoreContext>
}
