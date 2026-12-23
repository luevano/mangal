import { defineStore } from 'pinia'
import { shallowRef } from 'vue'
import client, { ok } from '@/api/client'
import { t } from '@/i18n'
import { useAction } from '@/composables/useAction'
import { useConfirm } from '@/stores/confirm'
import { watchBody, type WatchOptions } from '@/composables/watchOptions'

export interface ToWatch {
  provider: string
  mangaId: string
  title?: string
  // watched, or not any more
  changed?: () => void
}

// watching a manga, asked how first (WatchDialog, in the app: it outlives the menu that
// asked), and stopping
export const useWatching = defineStore('watching', () => {
  const asked = shallowRef<ToWatch>()
  const action = useAction()

  function start(m: ToWatch) {
    asked.value = m
  }
  async function add(options: WatchOptions) {
    const m = asked.value
    if (!m || action.busy.value) return
    const w = await action.run(
      () =>
        ok(
          client.POST('/v1/watches', {
            body: { provider: m.provider, manga_id: m.mangaId, ...watchBody(options) }
          })
        ),
      (w) => t('watches.toast.watching', { title: w.title })
    )
    // refused (a bad schedule): it stays as filled
    if (!w) return
    asked.value = undefined
    m.changed?.()
  }
  async function stop(id: number, m: ToWatch) {
    const yes = await useConfirm().ask({
      title: t('watches.stop.title', { title: m.title ?? m.mangaId }),
      body: t('watches.stop.body'),
      verb: t('plan.verb.stop_watching'),
      danger: true
    })
    if (!yes) return
    const r = await action.run(
      () => ok(client.DELETE('/v1/watches/{id}', { params: { path: { id } } })).then(() => true),
      t('watches.toast.stopped')
    )
    if (r) m.changed?.()
  }
  return { asked, start, add, stop }
})
