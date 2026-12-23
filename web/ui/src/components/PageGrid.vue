<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { RepackInsert } from '@/api/schemas'
import { coverFileURL, libraryPageURL } from '@/api/urls'
import { between } from '@/composables/useSelection'

const { t } = useI18n()

// a chapter's pages to leave out (a click, shift for a range) and the ones added between them:
// the repack's and the volume builder's
const props = defineProps<{
  manga: number
  path: string
  version?: number
  pageKey?: string
  // how many pages it has
  count: number
}>()
// page numbers, from 1
const removed = defineModel<number[]>('removed', { required: true })
const added = defineModel<RepackInsert[]>('added', { required: true })

// a place in front for the ones added there
const places = computed(() => Array.from({ length: props.count + 1 }, (_, i) => i))
const at = (after: number) => added.value.filter((a) => a.after === after)

let last: number | undefined
function toggle(n: number, range: boolean) {
  const off = new Set(removed.value)
  const list = range && last ? between(places.value, (p) => p, last, n).filter(Boolean) : [n]
  const out = range && last ? off.has(last) : !off.has(n)
  for (const p of list) {
    if (out) off.add(p)
    else off.delete(p)
  }
  if (!range) last = n
  removed.value = [...off].sort((a, b) => a - b)
}
</script>

<template>
  <div class="page-grid">
    <template v-for="n in places" :key="n">
      <button
        v-if="n"
        type="button"
        class="page btn p-0"
        :class="{ removed: removed.includes(n) }"
        :aria-pressed="removed.includes(n)"
        :title="t(removed.includes(n) ? 'repack.page_removed' : 'repack.page', { n })"
        data-test="repack-page"
        @mousedown.shift.prevent
        @click="toggle(n, $event.shiftKey)"
      >
        <img
          :src="libraryPageURL(manga, path, n - 1, version, pageKey)"
          loading="lazy"
          :alt="t('repack.page_alt', { n })"
        />
        <span class="num">{{ n }}</span>
      </button>
      <button
        v-for="(a, i) in at(n)"
        :key="`a${i}`"
        type="button"
        class="page added btn p-0"
        :title="t('repack.added_page')"
        data-test="repack-added"
        @click="added = added.filter((x) => x !== a)"
      >
        <img :src="coverFileURL(manga, a.cover)" alt="" />
        <span class="num"><i class="bi bi-x-lg" /></span>
      </button>
    </template>
  </div>
</template>

<style scoped>
.page-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(90px, 1fr));
  gap: 0.5rem;
}
.page {
  position: relative;
  border: 2px solid transparent;
}
.page img {
  width: 100%;
  aspect-ratio: 2 / 3;
  object-fit: contain;
  background: var(--bs-tertiary-bg);
}
.page.added {
  border-color: var(--bs-success);
}
.page.removed {
  border-color: var(--bs-danger);
}
.page.removed img {
  opacity: 0.3;
}
.page .num {
  position: absolute;
  bottom: 2px;
  right: 4px;
  font-size: 0.75rem;
  background: var(--bs-body-bg);
  padding: 0 0.25rem;
}
</style>
