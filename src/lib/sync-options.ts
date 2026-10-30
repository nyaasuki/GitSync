export type SyncOpts = { syncTags: boolean; syncLfs: boolean; syncReleases: boolean }

// GitLab 的 Release 必须挂在标签上：开 Releases 自动开 Tags，关 Tags 自动关 Releases
export function toggleOption(o: SyncOpts, key: keyof SyncOpts): SyncOpts {
  const next = { ...o, [key]: !o[key] }
  if (key === 'syncReleases' && next.syncReleases) next.syncTags = true
  if (key === 'syncTags' && !next.syncTags) next.syncReleases = false
  return next
}
