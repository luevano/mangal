<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'

// every downloaded chapter read: a compact "All read" with card edges peeking out behind it
// that, hovered or focused, unfolds into what a click does: Find next (the provider's chapters, nothing else), then Read chapter N online and,
// with download, Download chapter N ▸ (its plan); "nothing new" when the provider has none
defineProps<{
  provider: string
  // undefined: not looked for yet; null: looked for, none
  next?: number | null
  finding?: boolean
  canDownload?: boolean
  // what a download gets ("no processing · CBZ")
  processing?: string
}>()
defineEmits<{ find: []; read: []; download: [] }>()
const { t } = useI18n()
</script>

<template>
  <div class="all-read d-inline-flex align-items-center" data-test="all-read">
    <span class="btn btn-sm btn-outline-success all-read-label" :title="t('library.all_read.tip')">
      <i class="bi bi-check2-all me-1" />{{ t('library.all_read.label') }}
    </span>
    <span class="all-read-actions" data-test="all-read-actions">
      <button
        v-if="next === undefined"
        type="button"
        class="btn btn-sm btn-outline-primary"
        :disabled="finding"
        :title="t('library.all_read.find_tip', { provider })"
        data-test="find-next"
        @click="$emit('find')"
      >
        <i class="bi bi-search me-1" />{{
          t(finding ? 'library.all_read.finding' : 'library.all_read.find')
        }}
      </button>
      <span
        v-else-if="next === null"
        class="btn btn-sm btn-outline-secondary disabled"
        data-test="nothing-new"
        >{{ t('library.all_read.nothing', { provider }) }}</span
      >
      <template v-else>
        <button
          type="button"
          class="btn btn-sm btn-primary"
          :title="t('library.all_read.read_online_tip', { provider })"
          data-test="read-next-online"
          @click="$emit('read')"
        >
          <i class="bi bi-book me-1" />{{ t('library.all_read.read_online', { n: num(next) }) }}
        </button>
        <button
          v-if="canDownload"
          type="button"
          class="opens btn btn-sm btn-outline-primary"
          :title="processing"
          data-test="download-next"
          @click="$emit('download')"
        >
          <i class="bi bi-download me-1" />{{ t('library.all_read.download', { n: num(next) }) }}
        </button>
      </template>
    </span>
  </div>
</template>

<style scoped>
/* the actions are folded at rest and unfold on hover or focus (a width and opacity
   transition); folded, two card edges peek out behind the pill in the actions' colour, so
   it's clear there's more under it */
.all-read-actions {
  display: inline-flex;
  gap: 0.25rem;
  max-width: 0;
  opacity: 0;
  overflow: hidden;
  white-space: nowrap;
  transition:
    max-width 0.25s ease,
    opacity 0.2s ease;
}
.all-read:hover .all-read-actions,
.all-read:focus-within .all-read-actions {
  max-width: 40rem;
  opacity: 1;
  margin-left: 0.25rem;
}
.all-read {
  margin-right: 0.5rem;
  transition: margin-right 0.25s ease;
}
.all-read:hover,
.all-read:focus-within {
  margin-right: 0;
}
.all-read-label {
  cursor: default;
  box-shadow:
    3px 0 0 -1px var(--bs-body-bg),
    4px 0 0 -1px var(--bs-primary),
    7px 0 0 -2px var(--bs-body-bg),
    8px 0 0 -2px color-mix(in srgb, var(--bs-primary) 55%, transparent);
  transition: box-shadow 0.2s ease;
}
.all-read:hover .all-read-label,
.all-read:focus-within .all-read-label {
  box-shadow: none;
}
@media (prefers-reduced-motion: reduce) {
  .all-read,
  .all-read-actions,
  .all-read-label {
    transition: none;
  }
}
</style>
