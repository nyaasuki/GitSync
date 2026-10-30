import { AnimatePresence, motion, useSpring } from 'motion/react'
import { useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { spring } from '../lib/motion'
import type { HourBucket } from '../lib/types'

const H = 180 // 主图高度
const PAD_TOP = 12
const STRIP = 28 // 失败事件轨道高度

/** 单调三次插值：曲线平滑，但不会在数据点之间过冲出负值 */
function monotonePath(pts: [number, number][]): string {
  const n = pts.length
  if (n < 2) return ''
  const dx = pts.slice(1).map((p, i) => p[0] - pts[i][0])
  const slope = pts.slice(1).map((p, i) => (p[1] - pts[i][1]) / dx[i])
  const t = pts.map((_, i) => {
    if (i === 0) return slope[0]
    if (i === n - 1) return slope[n - 2]
    return slope[i - 1] * slope[i] <= 0 ? 0 : (3 * (dx[i - 1] + dx[i])) / ((2 * dx[i] + dx[i - 1]) / slope[i - 1] + (dx[i] + 2 * dx[i - 1]) / slope[i])
  })
  let d = `M${pts[0][0]},${pts[0][1]}`
  for (let i = 0; i < n - 1; i++) {
    const h = dx[i] / 3
    d += ` C${pts[i][0] + h},${pts[i][1] + h * t[i]} ${pts[i + 1][0] - h},${pts[i + 1][1] - h * t[i + 1]} ${pts[i + 1][0]},${pts[i + 1][1]}`
  }
  return d
}

const hh = (h: number) => `${String(h).padStart(2, '0')}:00`

/** 过去 24 小时同步次数：平滑折线 + 下方失败事件轨道，悬停十字线跟随 */
export function SyncChart({ data }: { data: HourBucket[] }) {
  const gid = useId()
  const wrap = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(0)
  const [hover, setHover] = useState<number | null>(null)

  useLayoutEffect(() => {
    const el = wrap.current
    if (!el) return
    const ro = new ResizeObserver(([e]) => setW(e.contentRect.width))
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const totals = data.map((d) => d.success + d.failed)
  const top = Math.max(10, Math.ceil(Math.max(...totals) / 10) * 10)
  const x = (i: number) => (data.length < 2 ? 0 : (i / (data.length - 1)) * w)
  const y = (v: number) => PAD_TOP + (1 - v / top) * (H - PAD_TOP)
  const pts = totals.map((v, i) => [x(i), y(v)] as [number, number])
  const line = monotonePath(pts)
  const area = line && `${line} L${w},${H} L0,${H} Z`
  const last = pts[pts.length - 1]
  const maxFailed = Math.max(1, ...data.map((d) => d.failed))

  // 十字线位置用弹簧跟随，移动时有「吸附」的手感
  const cx = useSpring(0, { stiffness: 500, damping: 40 })
  const cy = useSpring(0, { stiffness: 500, damping: 40 })
  const tx = hover != null ? pts[hover][0] : null
  const ty = hover != null ? pts[hover][1] : null
  const tracking = useRef(false)
  useEffect(() => {
    if (tx == null || ty == null) {
      tracking.current = false
      return
    }
    // 第一次进入直接落位，避免十字线从左上角飞过来；之后才用弹簧跟随
    if (tracking.current) {
      cx.set(tx)
      cy.set(ty)
    } else {
      cx.jump(tx)
      cy.jump(ty)
      tracking.current = true
    }
  }, [tx, ty, cx, cy])

  const onMove = (e: React.PointerEvent) => {
    const r = e.currentTarget.getBoundingClientRect()
    const i = Math.round(((e.clientX - r.left) / r.width) * (data.length - 1))
    setHover(Math.max(0, Math.min(data.length - 1, i)))
  }

  const h = hover != null ? data[hover] : null
  const peak = totals.indexOf(Math.max(...totals))

  return (
    <div>
      {/* 读数区：默认显示当前小时，悬停时随指针切换 */}
      <div className="mb-4 flex items-end gap-6">
        <div>
          <p className="text-xs text-muted">{h ? hh(h.hour) : '本小时'}</p>
          <p className="tabular text-2xl font-semibold tracking-tight">
            {h ? h.success + h.failed : totals[totals.length - 1]}
            <span className="ml-1 text-sm font-normal text-muted">次</span>
          </p>
        </div>
        <div className="tabular text-xs text-muted">
          <p>
            失败 <span className="text-foreground">{h ? h.failed : data[data.length - 1]?.failed}</span>
          </p>
          <p>
            峰值 <span className="text-foreground">{totals[peak]}</span> 次 · {hh(data[peak]?.hour ?? 0)}
          </p>
        </div>
      </div>

      <div className="flex gap-3">
        <div className="tabular relative w-6 shrink-0 text-right text-[11px] text-muted" style={{ height: H }}>
          {[0, top / 2, top].map((t) => (
            <span key={t} className="absolute right-0 -translate-y-1/2 leading-none" style={{ top: y(t) }}>
              {t}
            </span>
          ))}
        </div>

        <div ref={wrap} className="relative flex-1 touch-pan-y" onPointerMove={onMove} onPointerLeave={() => setHover(null)}>
          {w > 0 && (
            <svg width={w} height={H + STRIP} className="block overflow-visible" role="img" aria-label="过去 24 小时同步次数折线图">
              <defs>
                <linearGradient id={gid} x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0%" stopColor="var(--accent)" stopOpacity="0.14" />
                  <stop offset="100%" stopColor="var(--accent)" stopOpacity="0" />
                </linearGradient>
              </defs>

              {[0, top / 2, top].map((t) => (
                <line key={t} x1={0} x2={w} y1={y(t)} y2={y(t)} stroke="var(--separator)" strokeDasharray={t === 0 ? undefined : '2 4'} />
              ))}

              <motion.path
                d={area}
                fill={`url(#${gid})`}
                initial={{ opacity: 0 }}
                animate={{ d: area, opacity: hover == null ? 1 : 0.6 }}
                transition={{ opacity: { duration: 0.6, delay: 0.3 }, d: spring.smooth }}
              />
              {/* 首次出现时从左到右「画」出曲线 */}
              <motion.path
                d={line}
                fill="none"
                stroke="var(--accent)"
                strokeWidth={2}
                strokeLinecap="round"
                strokeLinejoin="round"
                initial={{ pathLength: 0 }}
                animate={{ pathLength: 1, d: line }}
                transition={{ pathLength: { duration: 1.1, ease: [0.32, 0.72, 0, 1] }, d: spring.smooth }}
              />

              {/* 「现在」的呼吸点 */}
              {last && hover == null && (
                <g transform={`translate(${last[0]},${last[1]})`}>
                  <circle r={4} fill="var(--accent)" className="pulse-ring" style={{ transformBox: 'fill-box', transformOrigin: 'center' }} />
                  <circle r={4} fill="var(--accent)" stroke="var(--surface)" strokeWidth={2} />
                </g>
              )}

              {/* 失败事件轨道：每小时一格，圆点大小代表失败次数 */}
              <line x1={0} x2={w} y1={H + STRIP / 2} y2={H + STRIP / 2} stroke="var(--separator)" />
              {data.map((d, i) =>
                d.failed > 0 ? (
                  <motion.circle
                    key={i}
                    cx={x(i)}
                    cy={H + STRIP / 2}
                    fill="var(--danger)"
                    stroke="var(--surface)"
                    strokeWidth={2}
                    initial={{ r: 0 }}
                    animate={{ r: 4 + (d.failed / maxFailed) * 2.5 }}
                    transition={{ ...spring.bouncy, delay: 0.6 + i * 0.02 }}
                  />
                ) : null,
              )}

              <AnimatePresence>
                {hover != null && (
                  <motion.g initial={{ opacity: 0 }} animate={{ opacity: 1 }} exit={{ opacity: 0 }} transition={{ duration: 0.15 }}>
                    <motion.line x1={cx} x2={cx} y1={PAD_TOP} y2={H + STRIP} stroke="var(--muted)" strokeOpacity={0.4} />
                    <motion.circle cx={cx} cy={cy} r={5} fill="var(--accent)" stroke="var(--surface)" strokeWidth={2.5} />
                  </motion.g>
                )}
              </AnimatePresence>
            </svg>
          )}
        </div>
      </div>

      <div className="tabular mt-2 ml-9 flex justify-between text-[11px] text-muted">
        {data.filter((_, i) => i % 6 === 0).map((d) => (
          <span key={d.hour}>{hh(d.hour)}</span>
        ))}
        <span>现在</span>
      </div>
      <div className="mt-3 ml-9 flex items-center gap-4 text-xs text-muted">
        <span className="inline-flex items-center gap-1.5">
          <span className="h-0.5 w-3 rounded-full bg-accent" />同步次数
        </span>
        <span className="inline-flex items-center gap-1.5">
          <span className="size-2 rounded-full bg-danger" />失败事件
        </span>
      </div>
    </div>
  )
}
