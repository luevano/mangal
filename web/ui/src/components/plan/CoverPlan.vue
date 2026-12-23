<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { coverFileURL, coverURL } from '@/api/urls'
import CoverImg from '@/components/CoverImg.vue'
import FileChip from '@/components/FileChip.vue'
import { sourceNames } from '@/composables/format'
import { useProviders } from '@/stores/providers'
import type { CoverDetail } from './types'

const { t } = useI18n()

// a cover switch (kind cover): the two covers side by side, current → new, and where each file goes
defineProps<{ detail: CoverDetail }>()
const providers = useProviders()
const source = (s: string) =>
  s === 'custom'
    ? t('plan.cover.uploaded')
    : s === 'file'
      ? t('plan.cover.found_in_folder')
      : (sourceNames[s] ?? providers.name(s))
</script>

<template>
  <div class="cover-plan small" data-test="cover-plan">
    <figure v-if="detail.old" class="m-0 text-center" data-test="cover-plan-old">
      <div class="cover-plan-img">
        <CoverImg
          size="card"
          :src="detail.old.id ? coverFileURL(detail.manga, detail.old.id) : coverURL(detail.manga)"
        />
      </div>
      <figcaption class="mt-1">
        <div class="text-secondary">
          {{ t('plan.cover.now', { source: source(detail.old.source) }) }}
        </div>
        <div>
          <FileChip :path="detail.old_file!" /> <i class="bi bi-arrow-right text-secondary" />
          <FileChip :path="`.covers/${detail.old.file}`" />
        </div>
      </figcaption>
    </figure>
    <i v-if="detail.old" class="bi bi-arrow-right fs-3 text-secondary align-self-center" />
    <figure class="m-0 text-center" data-test="cover-plan-new">
      <div class="cover-plan-img">
        <CoverImg size="card" :src="coverFileURL(detail.manga, detail.cover.id)" />
      </div>
      <figcaption class="mt-1">
        <div class="text-secondary">
          {{ t('plan.cover.new', { source: source(detail.cover.source) }) }}
        </div>
        <div>
          <FileChip :path="`.covers/${detail.cover.file}`" />
          <i class="bi bi-arrow-right text-secondary" /> <FileChip :path="detail.file" />
        </div>
      </figcaption>
    </figure>
  </div>
  <p class="small text-secondary mt-2 mb-0">{{ t('plan.cover.files_move') }}</p>
</template>

<style scoped>
/* one row whatever the dialog's width: now → new, the covers small, the file moves under them */
.cover-plan {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  gap: 0.75rem;
  align-items: start;
}
.cover-plan > figure:only-child {
  grid-column: 1 / -1;
}
.cover-plan-img {
  width: 9rem;
  margin: 0 auto;
}
</style>
