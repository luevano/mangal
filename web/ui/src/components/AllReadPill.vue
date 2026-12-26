<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { num } from '@/composables/format'
import FoldedActions from '@/components/FoldedActions.vue'

// every downloaded chapter read: a compact "All read" with its actions folded behind it
// (FoldedActions) that, hovered or focused, unfold into what a click does: Find next (the provider's chapters, nothing else), then, each
// with its permission, Read chapter N online and Download chapter N ▸ (its plan); "nothing new" when the provider has none
defineProps<{
  provider: string
  // undefined: not looked for yet; null: looked for, none
  next?: number | null
  finding?: boolean
  canRead?: boolean
  canDownload?: boolean
  // what a download gets ("no processing · CBZ")
  processing?: string
}>()
defineEmits<{ find: []; read: []; download: [] }>()
const { t } = useI18n()
</script>

<template>
  <FoldedActions data-test="all-read">
    <template #label>
      <span
        class="btn btn-sm btn-outline-success all-read-label"
        style="cursor: default"
        :title="t('library.all_read.tip')"
      >
        <i class="bi bi-check2-all me-1" />{{ t('library.all_read.label') }}
      </span>
    </template>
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
    <span
      v-else-if="!canRead && !canDownload"
      class="btn btn-sm btn-outline-secondary disabled"
      data-test="next-found"
      >{{ t('library.all_read.found', { n: num(next) }) }}</span
    >
    <template v-else>
      <button
        v-if="canRead"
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
  </FoldedActions>
</template>
