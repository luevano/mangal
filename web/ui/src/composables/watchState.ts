import type { Watch } from '@/api/schemas'
import { t } from '@/i18n'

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
  if (w.hold) out.push({ text: t('app.watch_state.on_hold', { hold: w.hold }), cls: 'text-bg-secondary' })
  else if (w.enabled === false) out.push({ text: t('app.watch_state.paused'), cls: 'text-bg-secondary' })
  else if (w.waiting_for) out.push({ text: t('app.watch_state.waiting_for', { tool: w.waiting_for }), cls: 'text-bg-secondary', title: t('app.watch_state.waiting_tip') })
  if (w.needs_relink) out.push({ text: t(w.relink_kind === 'provider' ? 'app.watch_state.needs_provider' : 'app.watch_state.needs_relink'), cls: 'text-bg-warning', title: w.relink_reason })
  if (w.provider_missing) out.push({ text: t('app.watch_state.no_provider'), cls: 'text-bg-danger', title: t('app.watch_state.no_provider_tip') })
  if (w.last_error) out.push({ text: w.failures ? t('app.watch_state.errors', { n: w.failures }) : t('app.watch_state.error'), cls: 'text-bg-danger', title: w.last_error })
  return out
}
