import { Input } from '@heroui/react'
import { Search, SearchX } from 'lucide-react'
import { AnimatePresence, motion } from 'motion/react'
import { useState } from 'react'
import { MirrorCard } from '../components/MirrorCard'
import { Segmented } from '../components/motion-primitives'
import { stagger } from '../lib/motion'
import { useStore } from '../lib/store-context'
import type { Mirror } from '../lib/types'

type Filter = 'all' | 'active' | 'failed' | 'paused'

const match: Record<Filter, (m: Mirror) => boolean> = {
  all: () => true,
  active: (m) => m.status === 'syncing' || m.status === 'queued',
  failed: (m) => m.status === 'failed',
  paused: (m) => m.status === 'paused',
}

export function Mirrors() {
  const { mirrors } = useStore()
  const [filter, setFilter] = useState<Filter>('all')
  const [query, setQuery] = useState('')

  const q = query.trim().toLowerCase()
  const shown = mirrors.filter((m) => match[filter](m) && (!q || m.source.toLowerCase().includes(q) || m.target.toLowerCase().includes(q)))
  const count = (f: Filter) => mirrors.filter(match[f]).length

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-3">
        <Segmented
          ariaLabel="按状态筛选"
          value={filter}
          onChange={setFilter}
          options={[
            { value: 'all', label: '全部', count: count('all') },
            { value: 'active', label: '同步中', count: count('active') },
            { value: 'failed', label: '失败', count: count('failed') },
            { value: 'paused', label: '已暂停', count: count('paused') },
          ]}
        />
        <div className="relative ml-auto w-72 max-sm:w-full">
          <Search className="pointer-events-none absolute top-1/2 left-3 z-10 size-4 -translate-y-1/2 text-muted" />
          <Input
            aria-label="搜索镜像"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder="搜索仓库或目标路径"
            className="w-full pl-9"
          />
        </div>
      </div>

      <motion.div variants={stagger(0.04)} initial="initial" animate="animate" className="grid grid-cols-1 items-start gap-4 lg:grid-cols-2 2xl:grid-cols-3">
        <AnimatePresence mode="popLayout">
          {shown.map((m) => (
            <MirrorCard key={m.id} mirror={m} />
          ))}
        </AnimatePresence>
      </motion.div>

      <AnimatePresence>
        {shown.length === 0 && (
          <motion.div
            initial={{ opacity: 0, y: 8, filter: 'blur(4px)' }}
            animate={{ opacity: 1, y: 0, filter: 'blur(0px)' }}
            exit={{ opacity: 0 }}
            className="grid place-items-center py-20 text-center text-sm text-muted"
          >
            <SearchX className="mb-3 size-8" strokeWidth={1.5} />
            没有符合条件的镜像
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  )
}
