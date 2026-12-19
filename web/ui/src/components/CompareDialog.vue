<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { libraryPageURL, previewPageURL } from '@/api/urls'
import ModalShell from '@/components/ModalShell.vue'
import { useLoad } from '@/composables/useLoad'

// two versions of a chapter side by side (MANGA-102), page by page: both panes zoom and
// scroll together. A side's version is undefined for the chapter as it is; a preview's
// side (a repack held in memory) has its id and page count. The footer slot (a preview's
// Keep / Discard) makes it a dialog with an action: no closing on a click outside.
export interface CompareSide {
  version?: number
  preview?: string
  pages?: number
  label: string
}
const props = defineProps<{ open: boolean; manga: number; path: string; left: CompareSide; right: CompareSide }>()
const emit = defineEmits<{ close: [] }>()

const pagesOf = (side: () => CompareSide) =>
  useLoad(
    () =>
      props.open && !side().preview
        ? ok(client.GET('/v1/library/mangas/{id}/pages', { params: { path: { id: props.manga }, query: { path: props.path, version: side().version } } }))
        : Promise.resolve(undefined),
    [() => props.open, () => props.path, () => side().version]
  )
const leftPages = pagesOf(() => props.left)
const rightPages = pagesOf(() => props.right)
const counts = computed(() => [
  props.left.preview ? (props.left.pages ?? 0) : (leftPages.data.value?.pages.length ?? 0),
  props.right.preview ? (props.right.pages ?? 0) : (rightPages.data.value?.pages.length ?? 0)
])
const pageURL = (s: CompareSide, n: number, key?: string) =>
  s.preview ? previewPageURL(s.preview, n) : libraryPageURL(props.manga, props.path, n, s.version, key)
const last = computed(() => Math.max(...counts.value) - 1)

const page = ref(0)
// 100 fits the pane's width
const zoom = ref(100)
watch(
  () => props.open,
  () => {
    page.value = 0
    zoom.value = 100
  }
)
function go(n: number) {
  page.value = Math.min(Math.max(n, 0), Math.max(last.value, 0))
}
function onKey(e: KeyboardEvent) {
  if (e.key === 'ArrowRight' || e.key === 'PageDown') go(page.value + 1)
  else if (e.key === 'ArrowLeft' || e.key === 'PageUp') go(page.value - 1)
  else if (e.key === '+' || e.key === '=') zoom.value = Math.min(zoom.value + 25, 400)
  else if (e.key === '-') zoom.value = Math.max(zoom.value - 25, 25)
  else return
  e.preventDefault()
}

// one pane's scroll moves the other to the same place (as a fraction: the sizes differ)
const panes = ref<HTMLElement[]>([])
let syncing = false
function onScroll(i: number) {
  if (syncing) return
  const from = panes.value[i]
  const to = panes.value[1 - i]
  if (!from || !to) return
  const frac = (n: number, max: number) => (max > 0 ? n / max : 0)
  syncing = true
  to.scrollTop = frac(from.scrollTop, from.scrollHeight - from.clientHeight) * (to.scrollHeight - to.clientHeight)
  to.scrollLeft = frac(from.scrollLeft, from.scrollWidth - from.clientWidth) * (to.scrollWidth - to.clientWidth)
  requestAnimationFrame(() => (syncing = false))
}
const sides = computed(() => [
  { side: props.left, count: counts.value[0] ?? 0, key: leftPages.data.value?.key },
  { side: props.right, count: counts.value[1] ?? 0, key: rightPages.data.value?.key }
])
</script>

<template>
  <ModalShell :title="`Compare: ${left.label} and ${right.label}`" :open="open" dialog-class="modal-fullscreen" :dismissable="!$slots.footer" data-test="compare-dialog" @close="emit('close')">
    <div class="d-flex flex-column h-100" tabindex="0" @keydown="onKey">
      <div class="d-flex align-items-center gap-2 mb-2 small flex-wrap">
        <div class="btn-group btn-group-sm">
          <button type="button" class="btn btn-outline-secondary" :disabled="page <= 0" title="Previous page (←)" data-test="compare-prev" @click="go(page - 1)">‹</button>
          <span class="btn btn-outline-secondary disabled" data-test="compare-page">page {{ page + 1 }} of {{ last + 1 }}</span>
          <button type="button" class="btn btn-outline-secondary" :disabled="page >= last" title="Next page (→)" data-test="compare-next" @click="go(page + 1)">›</button>
        </div>
        <div class="btn-group btn-group-sm">
          <button type="button" class="btn btn-outline-secondary" title="Zoom out (-)" @click="zoom = Math.max(zoom - 25, 25)">−</button>
          <button type="button" class="btn btn-outline-secondary" title="Fit the width" data-test="compare-zoom" @click="zoom = 100">{{ zoom }}%</button>
          <button type="button" class="btn btn-outline-secondary" title="Zoom in (+)" data-test="compare-zoom-in" @click="zoom = Math.min(zoom + 25, 400)">+</button>
        </div>
        <span class="text-secondary">Both sides scroll and zoom together. Page counts differ when pages were removed or split.</span>
      </div>
      <div class="row g-2 flex-grow-1 compare-row">
        <div v-for="(s, i) in sides" :key="i" class="col-6 d-flex flex-column">
          <div class="small fw-semibold mb-1">{{ s.side.label }} <span class="text-secondary fw-normal">({{ s.count }} pages)</span></div>
          <div ref="panes" class="pane flex-grow-1" data-test="compare-pane" @scroll="onScroll(i)">
            <img
              v-if="page < s.count"
              :src="pageURL(s.side, page, s.key)"
              :style="{ width: `${zoom}%` }"
              :alt="`${s.side.label}, page ${page + 1}`"
              data-test="compare-image"
            />
            <div v-else class="text-secondary small p-3">no page {{ page + 1 }}</div>
          </div>
        </div>
      </div>
    </div>
    <template v-if="$slots.footer" #footer><slot name="footer" /></template>
  </ModalShell>
</template>

<style scoped>
.compare-row {
  min-height: 0;
}
.pane {
  overflow: auto;
  height: calc(100vh - 12rem);
  background: var(--bs-tertiary-bg);
}
.pane img {
  display: block;
  max-width: none;
  margin: 0 auto;
}
</style>
