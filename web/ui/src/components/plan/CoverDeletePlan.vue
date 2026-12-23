<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { coverFileURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import { num, sourceNames } from '@/composables/format'
import { useProviders } from '@/stores/providers'
import type { CoverDeleteDetail } from './types'

const { t } = useI18n()

// a cover delete (kind cover-delete): each cover that goes, with its volume and source
defineProps<{ detail: CoverDeleteDetail }>()
const providers = useProviders()
const source = (s: string) =>
  s === 'custom'
    ? t('plan.cover.uploaded')
    : s === 'file'
      ? t('plan.cover.found_in_folder')
      : s === 'page'
        ? t('covers.page')
        : (sourceNames[s] ?? providers.name(s))
const volumes = (list: number[]) => list.map(num).join(', ')
</script>

<template>
  <div class="d-flex flex-wrap gap-3 small" data-test="cover-delete-plan">
    <figure
      v-for="d in detail.covers"
      :key="d.cover.id"
      class="m-0 text-center cover-delete"
      data-test="cover-delete"
    >
      <CoverImg size="card" :src="coverFileURL(detail.manga, d.cover.id)" />
      <figcaption class="mt-1">
        <div>
          {{
            d.cover.volume
              ? t('volumes.volume', { n: num(d.cover.volume) })
              : t('covers.whole_manga')
          }}
        </div>
        <div class="text-secondary">{{ source(d.cover.source) }}</div>
        <div v-if="d.main_of?.length" class="text-warning-emphasis" data-test="cover-main-of">
          {{ t('plan.cover.main_of', { volumes: volumes(d.main_of) }, d.main_of.length) }}
        </div>
        <div v-if="d.used_by?.length" class="text-secondary">
          {{ t('plan.cover.used_by', { volumes: volumes(d.used_by) }, d.used_by.length) }}
        </div>
      </figcaption>
    </figure>
  </div>
  <p v-if="detail.covers.length" class="small text-secondary mt-2 mb-0">
    {{ t('plan.cover.delete_note') }}
  </p>
</template>

<style scoped>
.cover-delete {
  width: 7rem;
}
</style>
