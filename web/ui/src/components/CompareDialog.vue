<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { libraryPageURL, previewPageURL } from '@/api/urls'
import type { ChapterVersion } from '@/api/schemas'
import ModalShell from '@/components/ModalShell.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionLabel from '@/components/VersionLabel.vue'
import { useLoad } from '@/composables/useLoad'

// two versions of a chapter side by side (MANGA-102), page by page: both panes zoom together
// and, while locked, scroll together. Each side pages on its own too (a version with extra
// covers or ads), the shared page buttons and keys then move both and keep the offset. A side's version is undefined for the chapter as it is; a preview's
// side (a repack held in memory) has its id and page count. The footer slot (a preview's
// Keep / Discard) makes it a dialog with an action: no closing on a click outside. A side
// with its version (about, and the chapter's versions) is shown as a version row says it,
// else by its label.
export interface CompareSide {
  version?: number
  preview?: string
  pages?: number
  label: string
  about?: ChapterVersion
}
const props = defineProps<{
  open: boolean
  manga: number
  path: string
  left: CompareSide
  right: CompareSide
  versions?: ChapterVersion[]
  mangaTitle?: string
}>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()

const pagesOf = (side: () => CompareSide) =>
  useLoad(
    () =>
      props.open && !side().preview
        ? ok(
            client.GET('/v1/library/mangas/{id}/pages', {
              params: {
                path: { id: props.manga },
                query: { path: props.path, version: side().version }
              }
            })
          )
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
  s.preview
    ? previewPageURL(s.preview, n)
    : libraryPageURL(props.manga, props.path, n, s.version, key)
const last = computed(() => Math.max(...counts.value) - 1)

// each version's page (left's, right's as given, whatever the swap): the top bar and the
// keys move both (keeping their offset), a side's own buttons only that side
const pages = ref([0, 0])
const atStart = computed(() => Math.min(...pages.value) <= 0)
const atEnd = computed(() => pages.value.every((p, i) => p >= (counts.value[i] ?? 0) - 1))
// 100 fits the pane's width
const zoom = ref(100)
const locked = ref(true)
const swapped = ref(false)
watch(
  () => props.open,
  () => {
    pages.value = [0, 0]
    zoom.value = 100
    locked.value = true
    swapped.value = false
  }
)
function go(d: number) {
  if ((d < 0 && atStart.value) || (d > 0 && atEnd.value)) return
  pages.value = pages.value.map((p) => p + d)
}
function shift(i: number, d: number) {
  pages.value = pages.value.map((p, j) =>
    j === i ? Math.min(Math.max(p + d, 0), Math.max((counts.value[i] ?? 0) - 1, 0)) : p
  )
}
function lineUp() {
  const p = Math.min(...pages.value)
  pages.value = [p, p]
}
function onKey(e: KeyboardEvent) {
  const [l, r] = sides.value.map((s) => s.idx)
  if (e.key === 'ArrowRight' || e.key === 'PageDown') go(1)
  else if (e.key === 'ArrowLeft' || e.key === 'PageUp') go(-1)
  else if (e.key === '[') shift(l!, -1)
  else if (e.key === ']') shift(l!, 1)
  else if (e.key === '{') shift(r!, -1)
  else if (e.key === '}') shift(r!, 1)
  else if (e.key === '+' || e.key === '=') zoom.value = Math.min(zoom.value + 25, 400)
  else if (e.key === '-') zoom.value = Math.max(zoom.value - 25, 25)
  else return
  e.preventDefault()
}

// one pane's scroll moves the other to the same place (as a fraction: the sizes differ)
const panes = ref<HTMLElement[]>([])
let syncing = false
function onScroll(i: number) {
  if (syncing || !locked.value) return
  const from = panes.value[i]
  const to = panes.value[1 - i]
  if (!from || !to) return
  const frac = (n: number, max: number) => (max > 0 ? n / max : 0)
  syncing = true
  to.scrollTop =
    frac(from.scrollTop, from.scrollHeight - from.clientHeight) *
    (to.scrollHeight - to.clientHeight)
  to.scrollLeft =
    frac(from.scrollLeft, from.scrollWidth - from.clientWidth) * (to.scrollWidth - to.clientWidth)
  requestAnimationFrame(() => (syncing = false))
}
// as shown, left to right
const sides = computed(() => {
  const out = [
    {
      idx: 0,
      side: props.left,
      count: counts.value[0] ?? 0,
      key: leftPages.data.value?.key,
      page: pages.value[0] ?? 0
    },
    {
      idx: 1,
      side: props.right,
      count: counts.value[1] ?? 0,
      key: rightPages.data.value?.key,
      page: pages.value[1] ?? 0
    }
  ]
  return swapped.value ? out.reverse() : out
})
// "right +2": the side that is ahead, by how many pages
const offset = computed(() => {
  const d = sides.value[1]!.page - sides.value[0]!.page
  return d === 0
    ? ''
    : t(d > 0 ? 'versions.compare.ahead_right' : 'versions.compare.ahead_left', { n: Math.abs(d) })
})
</script>

<template>
  <ModalShell
    :title="t('versions.compare.title', { left: left.label, right: right.label })"
    :open="open"
    dialog-class="modal-fullscreen"
    :dismissable="!$slots.footer"
    data-test="compare-dialog"
    @close="emit('close')"
  >
    <div class="d-flex flex-column h-100" tabindex="0" @keydown="onKey">
      <div class="d-flex align-items-center gap-2 mb-2 small flex-wrap">
        <div class="btn-group btn-group-sm">
          <button
            type="button"
            class="btn btn-outline-secondary"
            :disabled="atStart"
            :title="t('versions.compare.both_back')"
            data-test="compare-prev"
            @click="go(-1)"
          >
            ‹
          </button>
          <span class="btn btn-outline-secondary disabled" data-test="compare-page">{{
            t('versions.compare.page_of', { n: sides[0]!.page + 1, total: last + 1 })
          }}</span>
          <button
            type="button"
            class="btn btn-outline-secondary"
            :disabled="atEnd"
            :title="t('versions.compare.both_on')"
            data-test="compare-next"
            @click="go(1)"
          >
            ›
          </button>
        </div>
        <span
          v-if="offset"
          class="badge rounded-pill text-bg-info fw-normal"
          :title="t('versions.compare.offset_title')"
          data-test="compare-offset"
          >{{ offset }}</span
        >
        <button
          v-if="offset"
          type="button"
          class="btn btn-sm btn-outline-secondary"
          :title="t('versions.compare.line_up_title')"
          data-test="compare-line-up"
          @click="lineUp"
        >
          {{ t('versions.compare.line_up') }}
        </button>
        <div class="btn-group btn-group-sm">
          <button
            type="button"
            class="btn btn-outline-secondary"
            :title="t('versions.compare.zoom_out')"
            @click="zoom = Math.max(zoom - 25, 25)"
          >
            −
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary"
            :title="t('versions.compare.fit')"
            data-test="compare-zoom"
            @click="zoom = 100"
          >
            {{ zoom }}%
          </button>
          <button
            type="button"
            class="btn btn-outline-secondary"
            :title="t('versions.compare.zoom_in')"
            data-test="compare-zoom-in"
            @click="zoom = Math.min(zoom + 25, 400)"
          >
            +
          </button>
        </div>
        <div class="form-check form-switch mb-0" :title="t('versions.compare.lock_title')">
          <input
            id="compare-lock"
            v-model="locked"
            class="form-check-input"
            type="checkbox"
            data-test="compare-lock"
          /><label class="form-check-label" for="compare-lock">{{
            t('versions.compare.lock')
          }}</label>
        </div>
        <button
          type="button"
          class="btn btn-sm btn-outline-secondary"
          :title="t('versions.compare.swap')"
          data-test="compare-swap"
          @click="swapped = !swapped"
        >
          <i class="bi bi-arrow-left-right" />
        </button>
        <span class="text-secondary ms-auto">{{
          t('versions.compare.keys', { left_keys: '[ ]', right_keys: '{ }' })
        }}</span>
      </div>
      <div class="row g-2 flex-grow-1 compare-row">
        <div
          v-for="(s, i) in sides"
          :key="s.idx"
          class="col-6 d-flex flex-column"
          data-test="compare-side"
        >
          <div class="d-flex align-items-center gap-2 small mb-1">
            <span class="text-truncate" data-test="compare-side-label">
              <VersionLabel
                v-if="s.side.about"
                class="fw-semibold"
                :version="s.side.about"
                :versions="versions ?? [s.side.about]"
                :manga-title="mangaTitle"
              />
              <span v-else class="fw-semibold">{{ s.side.label }}</span>
            </span>
            <VersionBadges v-if="s.side.about" :version="s.side.about" />
            <div class="btn-group btn-group-sm ms-auto">
              <button
                type="button"
                class="btn btn-outline-secondary py-0"
                :disabled="s.page <= 0"
                :title="t('versions.compare.side_back', { key: i ? '{' : '[' })"
                data-test="compare-side-prev"
                @click="shift(s.idx, -1)"
              >
                ‹
              </button>
              <span
                class="btn btn-outline-secondary disabled py-0 text-nowrap"
                data-test="compare-side-page"
                >{{ t('versions.compare.page_of', { n: s.page + 1, total: s.count }) }}</span
              >
              <button
                type="button"
                class="btn btn-outline-secondary py-0"
                :disabled="s.page >= s.count - 1"
                :title="t('versions.compare.side_on', { key: i ? '}' : ']' })"
                data-test="compare-side-next"
                @click="shift(s.idx, 1)"
              >
                ›
              </button>
            </div>
          </div>
          <div ref="panes" class="pane flex-grow-1" data-test="compare-pane" @scroll="onScroll(i)">
            <img
              v-if="s.page < s.count"
              :src="pageURL(s.side, s.page, s.key)"
              :style="{ width: `${zoom}%` }"
              :alt="t('versions.compare.image_alt', { label: s.side.label, n: s.page + 1 })"
              data-test="compare-image"
            />
            <div v-else class="text-secondary small p-3">
              {{ t('versions.compare.no_page', { n: s.page + 1 }) }}
            </div>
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
