<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import type { Processing } from '@/api/schemas'
import InfoTip from '@/components/InfoTip.vue'
import SettingLink from '@/components/SettingLink.vue'
import { stepBadges } from '@/composables/processing'
import { useLoad } from '@/composables/useLoad'
import { useStatus } from '@/stores/status'

// what a download of the manga gets before it's queued (the server's resolution: its library
// manga's processing, else the default): "⚙ steps · format" or "no processing · format", the
// steps in a tip, a link to where it's set. processing: given steps instead (an add's own)
const props = defineProps<{
  provider?: string
  mangaId?: string
  library?: number
  processing?: Processing | null
}>()
const st = useStatus()
const { t } = useI18n()
const d = useLoad(
  () =>
    ok(
      client.GET('/v1/downloads/processing', {
        params: {
          query: { library_manga: props.library, provider: props.provider, manga_id: props.mangaId }
        }
      })
    ),
  [() => props.library, () => props.provider, () => props.mangaId]
)
const own = computed(() => props.processing !== undefined)
const steps = computed(() => (own.value ? props.processing : d.data.value?.processing))
const profile = computed(() => (own.value ? undefined : d.data.value?.profile))
const badges = computed(() => stepBadges(steps.value))
const whose = computed(() =>
  t(
    own.value
      ? 'processing.download.whose_own'
      : d.data.value?.library
        ? 'processing.download.whose_manga'
        : 'processing.download.whose_default'
  )
)
const tip = computed(() => {
  const f = d.data.value?.format ?? ''
  if (!badges.value.length)
    return t('processing.download.tip_none', { format: f, whose: whose.value })
  const args = {
    format: f,
    whose: whose.value,
    profile: profile.value ?? '',
    steps: badges.value.join(', ')
  }
  return t(
    profile.value ? 'processing.download.tip_steps_profile' : 'processing.download.tip_steps',
    args
  )
})
// the manga's processing on its page (More → Processing), else the server's default
const lib = computed(() => d.data.value?.library)
</script>

<template>
  <span
    v-if="d.data.value"
    class="d-inline-flex flex-wrap align-items-center gap-1 small"
    data-test="download-processing"
  >
    <span
      v-if="d.data.value.profile_deleted && !own"
      class="badge text-bg-danger"
      :title="t('processing.download.deleted_profile_tip')"
      >{{ t('processing.download.deleted_profile') }}</span
    >
    <span v-else class="badge text-bg-light border" data-test="download-processing-badge">
      <i class="bi bi-gear me-1" />
      <template v-if="badges.length"
        >{{ profile ? `${profile}: ` : '' }}{{ badges.join(' · ') }}</template
      >
      <template v-else>{{ t('processing.download.none') }}</template>
      · {{ d.data.value.format }}
    </span>
    <InfoTip :text="tip" />
    <template v-if="!own">
      <SettingLink
        v-if="lib && st.allows('PUT /v1/library/mangas/{id}/versions/processing')"
        :to="{ name: 'library-manga', params: { id: lib }, query: { processing: 1 } }"
        >{{ t('processing.download.change') }}</SettingLink
      >
      <SettingLink v-else-if="!lib" setting="download.process.profile">{{
        t('processing.download.change')
      }}</SettingLink>
    </template>
  </span>
</template>
