import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'

// your reads from the trackers: the state (with a library manga's own switch), and turning
// the scheduled sync on or off (your read.from_trackers)
export function useTrackerReads(manga?: () => number) {
  const { t } = useI18n()
  const st = useStatus()
  const action = useAction()
  const allowed = st.allows('GET /v1/me/tracking/reads')
  const state = useLoad(
    () =>
      allowed
        ? ok(
            client.GET('/v1/me/tracking/reads', {
              params: { query: { manga: manga?.() } }
            })
          )
        : Promise.resolve(undefined),
    manga ? [manga] : []
  )
  async function setAuto(on: boolean) {
    await action.run(
      () =>
        ok(
          client.PUT('/v1/me/settings/{key}', {
            params: { path: { key: 'read.from_trackers' } },
            body: { value: on }
          })
        ),
      on ? t('tracking.reads.turned_on') : undefined
    )
    await state.load()
  }
  return { state, action, allowed, setAuto }
}
