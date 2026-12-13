import type { Watch } from '@/api/schemas'

export type WatchLike = Partial<Pick<Watch, 'enabled' | 'hold' | 'needs_relink' | 'relink_kind' | 'relink_reason' | 'provider_missing' | 'waiting_for' | 'last_error' | 'failures'>>

export interface WatchState {
  text: string
  cls: string
  title?: string
}

// a watch's states in words, the same on every page (the list's badges, its page, the
// manga pages' watch badge); none = watched and fine
export function watchStates(w: WatchLike): WatchState[] {
  const out: WatchState[] = []
  if (w.hold) out.push({ text: `on hold: ${w.hold}`, cls: 'text-bg-secondary' })
  else if (w.enabled === false) out.push({ text: 'paused', cls: 'text-bg-secondary' })
  else if (w.waiting_for) out.push({ text: `waiting for ${w.waiting_for}`, cls: 'text-bg-secondary', title: 'paused: its manga’s processing upscales with it, it resumes once the upscaler is available' })
  if (w.needs_relink) out.push({ text: w.relink_kind === 'provider' ? 'needs a new provider' : 'needs a re-link', cls: 'text-bg-warning', title: w.relink_reason })
  if (w.provider_missing) out.push({ text: 'no provider', cls: 'text-bg-danger', title: 'its provider isn’t installed' })
  if (w.last_error) out.push({ text: `error${w.failures ? ` ×${w.failures}` : ''}`, cls: 'text-bg-danger', title: w.last_error })
  return out
}
