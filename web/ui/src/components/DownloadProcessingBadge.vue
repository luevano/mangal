<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Processing } from '@/api/schemas'
import { RouterLink } from 'vue-router'
import ProcessingDialog from '@/components/ProcessingDialog.vue'
import { useDownloadProcessing } from '@/composables/downloadProcessing'
import { stepBadges } from '@/composables/processing'
import { useStatus } from '@/stores/status'

// what a download of the manga gets before it's queued (the server's resolution: its library
// manga's processing, else the default; asked again when that changes): "⚙ steps · format" or
// "no processing · format", the steps in a tip, a link to where it's set. processing: given
// steps instead (an add's own)
const props = defineProps<{
  provider?: string
  mangaId?: string
  library?: number
  processing?: Processing | null
  // the manga's title, for its processing dialog
  title?: string
}>()
const st = useStatus()
const { t } = useI18n()
const d = useDownloadProcessing(() => ({
  library: props.library,
  provider: props.provider,
  mangaId: props.mangaId
}))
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
// the manga's processing on its page (Settings → Processing), else the server's default
const lib = computed(() => d.data.value?.library)
// the manga's processing dialog, opened here (on a provider manga's page too)
const dialog = ref(false)
// what clicking it does: the manga's dialog, the server's default in Config, or nothing (an
// add's own steps, or nobody who may change it)
const act = computed(() => {
  if (own.value) return undefined
  if (lib.value)
    return st.allows('PUT /v1/library/mangas/{id}/versions/processing') ? 'dialog' : undefined
  return st.allows('PUT /v1/config/{key}') ? 'config' : undefined
})
</script>

<template>
  <span
    v-if="d.data.value"
    class="d-inline-flex flex-wrap align-items-center gap-1"
    data-test="download-processing"
  >
    <span
      v-if="d.data.value.profile_deleted && !own"
      class="badge text-bg-danger"
      :title="t('processing.download.deleted_profile_tip')"
      >{{ t('processing.download.deleted_profile') }}</span
    >
    <!-- the badge is the button (the manga's processing, else the server's default), the
         tip its tooltip -->
    <component
      :is="act === 'config' ? RouterLink : act === 'dialog' ? 'button' : 'span'"
      v-else
      :type="act === 'dialog' ? 'button' : undefined"
      :to="
        act === 'config' ? { name: 'config', query: { q: 'download.process.profile' } } : undefined
      "
      class="badge text-bg-light border"
      :title="tip"
      data-test="download-processing-badge"
      @click="act === 'dialog' && (dialog = true)"
    >
      <i class="bi bi-gear" />
      <template v-if="badges.length"
        >{{ profile ? `${profile}: ` : '' }}{{ badges.join(' · ') }}</template
      >
      <template v-else>{{ t('processing.download.none') }}</template>
      · {{ d.data.value.format }}
    </component>
    <ProcessingDialog
      v-if="lib"
      :open="dialog"
      :manga="lib"
      :title="title ?? ''"
      @close="dialog = false"
    />
  </span>
</template>
