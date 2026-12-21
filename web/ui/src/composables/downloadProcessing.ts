import { computed, onScopeDispose, ref } from 'vue'
import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import { useChanges } from '@/stores/changes'
import { useEvents } from '@/stores/events'
import { useProfiles } from '@/stores/profiles'
import { stepBadges } from './processing'
import { useLoad } from './useLoad'

export interface ProcessingOf {
  library?: number
  provider?: string
  mangaId?: string
}

// what a download of the manga gets (the server's resolution: its library manga's
// processing, else the default), asked again when it may have changed: the library (a
// manga's processing), the settings (the default) or the profiles changing, no polling.
// label: "Profile: upscale 2× · WebP 90 · CBZ" or "no processing · CBZ"
export function useDownloadProcessing(of: () => ProcessingOf) {
  const changes = useChanges()
  const profiles = useProfiles()
  const settings = ref(0)
  onScopeDispose(useEvents().on('settings', () => settings.value++))
  const d = useLoad(() => {
    const o = of()
    return ok(
      client.GET('/v1/downloads/processing', {
        params: { query: { library_manga: o.library, provider: o.provider, manga_id: o.mangaId } }
      })
    )
  }, [() => JSON.stringify(of()), () => changes.version, settings, () => profiles.list])
  const badges = computed(() => stepBadges(d.data.value?.processing))
  const label = computed(() => {
    const x = d.data.value
    if (!x) return ''
    const steps = badges.value.length
      ? `${x.profile ? `${x.profile}: ` : ''}${badges.value.join(' · ')}`
      : t('processing.download.none')
    return `${steps} · ${x.format}`
  })
  return { ...d, badges, label }
}
