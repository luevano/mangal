<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { LibraryCover } from '@/api/schemas'
import CoverBadges from '@/components/CoverBadges.vue'
import ProviderName from '@/components/ProviderName.vue'
import TimeText from '@/components/TimeText.vue'
import { size, sourceNames } from '@/composables/format'

const { t } = useI18n()

// what a library manga's cover is, in two lines: where it's from, since when, its badges; then
// its size and format. plain: the badges are elsewhere (a card has them on the image)
const props = defineProps<{ cover: LibraryCover; main?: boolean; plain?: boolean }>()
const OWN: Record<string, string> = {
  custom: 'covers.uploaded',
  page: 'covers.page',
  file: 'covers.folder'
}
const source = computed(() => {
  const own = OWN[props.cover.source]
  return own ? t(own) : sourceNames[props.cover.source]
})
const extension = computed(() => props.cover.file.split('.').pop()?.toUpperCase())
</script>

<template>
  <div class="small min-w-0">
    <div class="d-flex flex-wrap align-items-center column-gap-1">
      <span class="text-truncate" :title="cover.file"
        ><template v-if="source">{{ source }}</template
        ><ProviderName v-else :id="cover.source" />
        <span class="text-secondary ms-1">· <TimeText :at="cover.added" /></span
      ></span>
      <CoverBadges v-if="!plain" :cover="cover" :main="main" />
    </div>
    <div class="text-secondary" data-test="cover-quality">
      <template v-if="cover.width">{{ cover.width }}×{{ cover.height }} · </template
      >{{ size(cover.size) }} · {{ extension }}
    </div>
  </div>
</template>
