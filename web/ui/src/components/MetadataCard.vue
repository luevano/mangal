<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MetadataResult } from '@/api/schemas'
import { richText } from '@/composables/richText'
import { imageURL } from '@/api/urls'
import { num } from '@/composables/format'
import CoverImg from '@/components/CoverImg.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'

// a metadata site's manga, the same everywhere (the picker's results, what's bound now, a
// replace's before and after): cover, title and year, format, status, chapters, authors, its
// id and the description; badges adds next to the id, the default slot on the right (buttons)
defineProps<{ r: MetadataResult; source: string }>()
// the description: 2 lines, "more" opens it whole (only when it's cut)
const { t } = useI18n()
const desc = ref<HTMLElement>()
const cut = ref(false)
const whole = ref(false)
onMounted(() =>
  nextTick(
    () => (cut.value = !!desc.value && desc.value.scrollHeight > desc.value.clientHeight + 1)
  )
)
</script>

<template>
  <div class="d-flex gap-3 align-items-start">
    <CoverImg size="pick" :src="r.cover ? imageURL(r.cover) : undefined" />
    <div class="me-auto min-w-0">
      <div class="fw-semibold">
        {{ r.title }}<span v-if="r.year" class="text-secondary fw-normal"> ({{ r.year }})</span>
      </div>
      <div class="small text-secondary dot-list">
        <span v-if="r.format">{{ r.format.toLowerCase() }}</span>
        <span v-if="r.status"><PublicationBadge :status="r.status" /></span>
        <span v-if="r.chapters">{{
          t('metadata.chapters', { n: num(r.chapters) }, r.chapters)
        }}</span>
        <span v-if="r.authors?.length">{{ r.authors.slice(0, 2).join(', ') }}</span>
      </div>
      <div class="small">
        <MetaIDBadge :source="source" :id="r.id" :url="r.url" />
        <slot name="badges" />
      </div>
      <template v-if="r.description">
        <!-- eslint-disable-next-line vue/no-v-html -- sanitized by richText -->
        <div
          ref="desc"
          class="small mt-1 card-description"
          :class="{ 'clamp-2': !whole }"
          v-html="richText(r.description)"
        />
        <button v-if="cut" type="button" class="btn btn-link btn-sm p-0" @click="whole = !whole">
          {{ whole ? t('manga.less') : t('manga.more') }}
        </button>
      </template>
    </div>
    <slot />
  </div>
</template>

<style scoped>
.card-description :deep(p) {
  margin-bottom: 0.25em;
}
</style>
