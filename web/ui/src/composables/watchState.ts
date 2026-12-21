import type { Watch } from '@/api/schemas'
import { i18n, t, tCode } from '@/i18n'
import { stateClass } from '@/composables/jobKinds'

export type WatchLike = Partial<
  Pick<
    Watch,
    | 'enabled'
    | 'hold'
    | 'needs_relink'
    | 'relink_kind'
    | 'relink_reason'
    | 'relink_reason_code'
    | 'relink_reason_args'
    | 'provider_missing'
    | 'waiting_for'
    | 'last_error'
    | 'failures'
  >
>

export interface WatchState {
  text: string
  cls: string
  title?: string
}

// a watch's states in words, the same on every page (the list's badges, its page, the
// manga pages' watch badge); none = watched and fine
export function watchStates(w: WatchLike): WatchState[] {
  const out: WatchState[] = []
  if (w.hold) out.push({ text: holdLabel(w.hold), cls: stateClass.hold! })
  else if (w.enabled === false)
    out.push({ text: t('watches.state.paused'), cls: stateClass.paused! })
  else if (w.waiting_for)
    out.push({
      text: t('watches.state.waiting_for', { name: w.waiting_for }),
      cls: 'text-bg-secondary',
      title: t('watches.state.waiting_tip')
    })
  if (w.needs_relink)
    out.push({
      text: t(
        w.relink_kind === 'provider'
          ? 'watches.state.needs_new_provider'
          : 'watches.state.needs_relink'
      ),
      cls: 'text-bg-warning',
      title: w.relink_reason && tCode(w.relink_reason_code, w.relink_reason_args, w.relink_reason)
    })
  if (w.provider_missing)
    out.push({
      text: t('watches.state.no_provider'),
      cls: 'text-bg-danger',
      title: t('watches.state.no_provider_tip')
    })
  if (w.last_error)
    out.push({
      text: w.failures ? t('watches.state.errors', { n: w.failures }) : t('watches.state.error'),
      cls: 'text-bg-danger',
      title: w.last_error
    })
  return out
}

// holdLabel is a hold mark in words, "on hold: hiatus" (library.HoldLabel)
export function holdLabel(hold: string): string {
  const code = `library.hold_label.${hold}`
  return i18n.global.te(code) ? t(code) : t('watches.state.on_hold', { hold })
}
