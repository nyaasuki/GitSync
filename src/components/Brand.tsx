/** GitHub / GitLab 小图标（lucide 不含品牌图标，这里用极简几何形示意） */
export function SourceIcon({ kind, className = 'size-4' }: { kind: 'github' | 'gitlab'; className?: string }) {
  if (kind === 'github')
    return (
      <svg viewBox="0 0 16 16" className={className} fill="currentColor" aria-label="GitHub">
        <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8" />
      </svg>
    )
  return (
    <svg viewBox="0 0 24 24" className={className} aria-label="GitLab">
      <path fill="#E24329" d="m12 22.2 4.1-12.6H7.9z" />
      <path fill="#FC6D26" d="M12 22.2 7.9 9.6H2.1z" />
      <path fill="#FCA326" d="M2.1 9.6.9 13.3c-.1.3 0 .7.3.9L12 22.2z" />
      <path fill="#E24329" d="M2.1 9.6h5.8L5.4 1.9c-.1-.4-.7-.4-.8 0z" />
      <path fill="#FC6D26" d="m12 22.2 4.1-12.6h5.8z" />
      <path fill="#FCA326" d="m21.9 9.6 1.2 3.7c.1.3 0 .7-.3.9L12 22.2z" />
      <path fill="#E24329" d="M21.9 9.6h-5.8l2.5-7.7c.1-.4.7-.4.8 0z" />
    </svg>
  )
}

const LOGO_PATH =
  'M170.7008 725.3504a128 128 0 1 1-0.0512 256.0512 128 128 0 0 1 0.0512-256.0512z m0 85.2992a42.7008 42.7008 0 1 0 0.0512 85.4528 42.7008 42.7008 0 0 0-0.0512-85.4528zM853.2992 384c23.552 0 42.7008 19.0976 42.7008 42.6496v426.6496c0 23.552-19.1488 42.7008-42.7008 42.7008H426.6496a42.7008 42.7008 0 0 1 0-85.3504h384v-384c0-23.552 19.0976-42.6496 42.6496-42.6496z m-256-256a42.7008 42.7008 0 1 1 0 85.2992h-384v384a42.7008 42.7008 0 1 1-85.2992 0V170.6496c0-23.552 19.0976-42.6496 42.6496-42.6496h426.6496zM853.3504 42.7008a128 128 0 1 1 0 256 128 128 0 0 1 0-256z m0 85.2992a42.7008 42.7008 0 1 0 0.0512 85.4528 42.7008 42.7008 0 0 0-0.0512-85.4528z'

export function LogoMark({ className = 'size-4' }: { className?: string }) {
  return (
    <svg viewBox="0 0 1024 1024" className={className} fill="currentColor" aria-hidden>
      <path d={LOGO_PATH} />
    </svg>
  )
}

/** 反色方块：浅色模式黑底白标，深色模式白底黑标 */
export function Logo() {
  return (
    <div className="grid size-8 place-items-center rounded-[10px] bg-foreground text-background transition-[background-color,color] duration-[var(--duration-base)]">
      <LogoMark className="size-[18px]" />
    </div>
  )
}
