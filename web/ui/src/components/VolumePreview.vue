<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { VolumeBook } from '@/api/schemas'
import { coverFileURL, libraryPageURL } from '@/api/urls'
import HelpText from '@/components/HelpText.vue'
import ModalShell from '@/components/ModalShell.vue'
import { num } from '@/composables/format'

const { t } = useI18n()

// a volume as its file would read, front to back: its covers, then each chapter's pages.
// Nothing is made for it: they're the pages of the files there now. repack: a chapter's pages
// can be added to or removed (the volume follows)
const props = defineProps<{
  open: boolean
  manga: number
  title: string
  book?: VolumeBook
  repack?: boolean
}>()
const emit = defineEmits<{ close: []; repack: [path: string] }>()

interface Pages {
  n: number
  key?: string
  error?: string
}
const pages = ref<Record<string, Pages>>({})
let round = 0
watch(
  () => props.open,
  async (open) => {
    const mine = ++round
    pages.value = {}
    if (!open) return
    // one after another, front to back
    for (const c of props.book?.chapters ?? []) {
      let p: Pages
      try {
        const r = await ok(
          client.GET('/v1/library/mangas/{id}/pages', {
            params: { path: { id: props.manga }, query: { path: c.path } }
          })
        )
        p = r.pdf ? { n: 0, error: t('repack.pdf') } : { n: r.pages.length, key: r.key }
      } catch (e) {
        p = { n: 0, error: errorMessage(e) }
      }
      if (mine !== round) return
      pages.value[c.path] = p
    }
  },
  { immediate: true }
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
        <button
          v-if="repack && !c.packed && pages[c.path]?.n"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 ms-auto"
          :title="t('volumes.preview.repack_tip')"
          data-test="preview-repack"
          @click="emit('repack', c.path)"
        >
          {{ t('volumes.preview.repack') }}
        </button>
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
