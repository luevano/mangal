<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { VolumeBook } from '@/api/schemas'
import { coverFileURL, libraryPageURL } from '@/api/urls'
import HelpText from '@/components/HelpText.vue'
import ModalShell from '@/components/ModalShell.vue'
import { useChapterPages } from '@/composables/chapterPages'
import { num } from '@/composables/format'

const { t } = useI18n()

// a volume as its file would read, front to back: its covers, then each chapter's pages.
// Nothing is made for it: they're the pages of the files there now.
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  book?: VolumeBook
}>()
const emit = defineEmits<{ close: [] }>()

const pages = useChapterPages(
  () => props.manga,
  () => (props.open ? (props.book?.chapters ?? []).map((c) => c.path) : [])
)
</script>

<template>
  <ModalShell
    :title="title"
    :open="open"
    size="large"
    data-test="volume-preview"
    @close="emit('close')"
  >
    <HelpText class="mt-0 mb-2">{{ t('volumes.preview.help') }}</HelpText>
    <template v-if="book?.covers?.length">
      <div class="small fw-semibold mb-1">
        {{ t('volumes.preview.covers', book.covers.length) }}
      </div>
      <div class="page-grid mb-3">
        <img
          v-for="c in book.covers"
          :key="c"
          :src="coverFileURL(manga, c)"
          alt=""
          data-test="preview-cover"
        />
      </div>
    </template>
    <section v-for="c in book?.chapters" :key="c.path" class="mb-3" data-test="preview-chapter">
      <div class="small d-flex flex-wrap align-items-center gap-2 mb-1">
        <span class="fw-semibold">{{ t('volumes.preview.chapter', { n: num(c.number) }) }}</span>
        <span v-if="c.title" class="text-break">{{ c.title }}</span>
        <span v-if="pages[c.path]?.n" class="text-secondary">{{
          t('volumes.preview.pages', pages[c.path]!.n)
        }}</span>
        <span v-if="!pages[c.path]" class="spinner-border spinner-border-sm text-secondary" />
      </div>
      <div v-if="pages[c.path]?.error" class="small text-warning">{{ pages[c.path]!.error }}</div>
      <div v-else class="page-grid">
        <img
          v-for="i in pages[c.path]?.n ?? 0"
          :key="i"
          :src="libraryPageURL(manga, c.path, i - 1, undefined, pages[c.path]!.key)"
          loading="lazy"
          :alt="t('repack.page_alt', { n: i })"
        />
      </div>
    </section>
  </ModalShell>
</template>

<style scoped>
.page-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(70px, 1fr));
  gap: 0.4rem;
}
.page-grid img {
  width: 100%;
  aspect-ratio: 2 / 3;
  object-fit: contain;
  background: var(--bs-tertiary-bg);
}
</style>
