<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { coverFileURL } from '@/api/urls'
import type { VolumeChapter, VolumeChapterRef, VolumeEntry } from '@/api/schemas'
import ColumnCells from '@/components/ColumnCells.vue'
import CoverImg from '@/components/CoverImg.vue'
import DropMenu from '@/components/DropMenu.vue'
import FileChip from '@/components/FileChip.vue'
import GetFromButton from '@/components/GetFromButton.vue'
import JobProgress from '@/components/JobProgress.vue'
import LoadState from '@/components/LoadState.vue'
import NoteBox from '@/components/NoteBox.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { type DownloadChapters, useChapterDownload } from '@/composables/chapterDownload'
import { languageName, num, size } from '@/composables/format'
import { libraryChapterColumns } from '@/composables/chapterColumns'
import { numberRanges } from '@/composables/leftOut'
import { showRow } from '@/composables/showRow'
import type { ColumnDef } from '@/composables/useColumns'
import { useLoad } from '@/composables/useLoad'
import { useProviders } from '@/stores/providers'
import { useStatus } from '@/stores/status'

const { t } = useI18n()
const providers = useProviders()
const st = useStatus()

// one volume of a library manga: a click opens its chapters, each to read or, when it's
// missing, to download; the missing ones are got in place, all at once or one by one
const props = defineProps<{
  manga: number
  volume: VolumeEntry
  canManage?: boolean
  canApply?: boolean
  // its file can be made, changed or taken apart
  canFile?: boolean
  canDismiss?: boolean
  download?: DownloadChapters
  canOther?: boolean
  // its chapters' columns
  cols?: ColumnDef[]
  // the provider its volumes were looked up on
  site?: string
  // opens it on the chapter at this path
  show?: string
}>()
// a downloaded chapter's row
defineSlots<{ chapter?(p: { path: string }): unknown }>()
const emit = defineEmits<{
  edit: []
  apply: []
  preview: []
  file: []
  apart: []
  set: [chapters: VolumeChapterRef[]]
  dismiss: [key: string]
  // these from a provider the manga isn't linked to
  other: [chapters: VolumeChapterRef[]]
}>()
const get = useChapterDownload(() => props.download)
const open = ref(false)
// the whole row opens it, but its own buttons and menus
function onRow(e: MouseEvent) {
  if (!(e.target as HTMLElement).closest('a, button, .dropdown-menu')) open.value = !open.value
}
const ON_DISK: Record<NonNullable<VolumeEntry['on_disk']>, string> = {
  file: 'bi-journal-bookmark',
  packed: 'bi-journal-bookmark-fill',
  folder: 'bi-folder2',
  ready: 'bi-files',
  waits: 'bi-files',
  separate: 'bi-files'
}
watch(
  () => props.show,
  (path) => {
    if (!path) return
    open.value = true
    showRow(path)
  },
  { immediate: true }
)

const missing = computed(() => props.volume.missing ?? [])
// only in other languages on its site: not needed for the volume to be complete
const extras = computed(() => props.volume.extras ?? [])
// the languages its site has them in, asked once the menu opens (one request)
const asked = ref(false)
const languages = useLoad(
  () =>
    asked.value
      ? ok(
          client.GET('/v1/library/mangas/{id}/volumes/languages', {
            params: {
              path: { id: props.manga },
              query: { number: extras.value.slice(0, 100).map((c) => c.number) }
            }
          })
        )
      : Promise.resolve(undefined),
  [asked, () => extras.value.map((c) => c.number).join()]
)
type Row = VolumeChapter & { missing: boolean; extra?: boolean }
const chapters = computed(() =>
  [
    ...props.volume.chapters.map((c) => ({ ...c, missing: false }) as Row),
    ...missing.value.map((c) => ({ ...c, missing: true }) as Row),
    ...extras.value.map((c) => ({ ...c, missing: true, extra: true }) as Row)
  ].sort((a, b) => a.number - b.number || (a.apart ?? 0) - (b.apart ?? 0))
)
// the number and the title on their own until the page gives its columns
const shownCols = computed(
  () => props.cols ?? libraryChapterColumns(() => false).filter((c) => c.fixed)
)
const numbers = (list: { number: number }[]) => numberRanges(list.map((c) => c.number))
const refs = (list: VolumeChapterRef[]) =>
  list.map(({ number, apart }) => (apart ? { number, apart } : { number }) as VolumeChapterRef)
</script>

<template>
  <li class="list-group-item p-0" data-test="volume">
    <div
      class="volume-head d-flex flex-wrap align-items-center gap-2 px-2 py-1"
      :class="{ open }"
      data-test="volume-head"
      @click="onRow"
    >
      <component
        :is="canManage ? 'button' : 'span'"
        :type="canManage ? 'button' : undefined"
        class="flex-shrink-0"
        :class="{ 'btn p-0 border-0': canManage }"
        :title="canManage ? t('volumes.main_cover') : undefined"
        :aria-label="canManage ? t('volumes.main_cover') : undefined"
        @click="canManage && emit('edit')"
      >
        <CoverImg
          size="thumb"
          :src="volume.cover ? coverFileURL(manga, volume.cover) : undefined"
        />
      </component>
      <div class="title min-w-0">
        <button
          type="button"
          class="btn btn-sm p-0 border-0 text-start"
          :aria-expanded="open"
          :title="t('volumes.open_tip')"
          data-test="open-volume"
          @click="open = !open"
        >
          <span class="d-block text-break">
            <i class="bi me-1 text-secondary" :class="open ? 'bi-chevron-up' : 'bi-chevron-down'" />
            <span class="fw-semibold">{{ t('volumes.volume', { n: num(volume.number) }) }}</span
            ><template v-if="volume.title">: {{ volume.title }}</template>
            <span v-if="volume.chapters.length" class="text-secondary ms-2">{{
              t('volumes.chapters', { chapters: numbers(volume.chapters) })
            }}</span>
          </span>
        </button>
        <div class="d-flex flex-wrap align-items-center gap-1">
          <span v-if="missing.length" class="badge text-bg-warning" data-test="volume-missing">{{
            t('volumes.missing', { chapters: numbers(missing) })
          }}</span>
          <span v-else-if="volume.complete" class="badge text-bg-success">{{
            t('volumes.complete')
          }}</span>
          <span
            v-else-if="volume.chapters.length"
            class="badge text-bg-light border"
            :title="t('volumes.latest_tip')"
            >{{ t('volumes.latest') }}</span
          >
          <DropMenu
            v-if="extras.length && st.allows('GET /v1/library/mangas/{id}/volumes/languages')"
            toggle-class="badge text-bg-light border"
            :caret="false"
            menu-class="languages small px-3 py-2"
            :title="t('volumes.extras_tip')"
            toggle-test="volume-extras"
            @opened="asked = true"
          >
            <template #toggle
              ><i class="bi bi-translate me-1" />{{
                t('volumes.extras', { chapters: numbers(extras) })
              }}</template
            >
            <div class="fw-semibold mb-1">
              {{ t('volumes.languages.title', { site: providers.name(site ?? '') }) }}
            </div>
            <LoadState
              :loading="languages.loading.value"
              :error="languages.error.value"
              :empty="languages.data.value?.length === 0"
              :empty-text="t('volumes.languages.none', { site: providers.name(site ?? '') })"
            />
            <div
              v-for="l in languages.data.value"
              :key="l.number"
              class="d-flex gap-2"
              data-test="extra-languages"
            >
              <b>{{ num(l.number) }}</b>
              <span>{{ l.languages.map(languageName).join(', ') }}</span>
            </div>
          </DropMenu>
          <span
            v-else-if="extras.length"
            class="badge text-bg-light border"
            :title="t('volumes.extras_tip')"
            ><i class="bi bi-translate me-1" />{{
              t('volumes.extras', { chapters: numbers(extras) })
            }}</span
          >
          <span
            v-if="volume.chapters.some((c) => c.source === 'manual')"
            class="badge text-bg-light border"
            :title="t('volumes.manual_tip')"
            ><i class="bi bi-hand-index me-1" />{{ t('volumes.manual') }}</span
          >
          <span
            v-if="volume.make"
            class="badge text-bg-light border"
            :title="t('volumes.make.by_hand_tip')"
            data-test="volume-by-hand"
            >{{ t('volumes.make.by_hand') }}</span
          >
          <span
            v-if="volume.on_disk"
            class="badge"
            :class="volume.on_disk === 'ready' ? 'text-bg-info' : 'text-bg-light border'"
            :title="t(`volumes.on_disk_tips.${volume.on_disk}`)"
            data-test="volume-on-disk"
            ><i class="bi me-1" :class="ON_DISK[volume.on_disk]" />{{
              t(`volumes.on_disk.${volume.on_disk}`)
            }}</span
          >
          <span
            v-if="volume.stale"
            class="badge text-bg-warning"
            :title="t('volumes.stale_tip')"
            data-test="volume-stale"
            >{{ t('volumes.stale') }}</span
          >
          <span v-if="volume.size" class="text-secondary small">{{ size(volume.size) }}</span>
          <FileChip v-if="volume.file" :path="volume.file.file" />
        </div>
      </div>
      <div class="d-flex flex-wrap justify-content-end gap-1 ms-auto">
        <GetFromButton
          v-if="download && missing.length"
          :manga="manga"
          :refs="refs(missing)"
          :label="volume.chapters.length ? t('volumes.get.missing') : t('volumes.get.all')"
          :title="t('volumes.get.tip', { chapters: numbers(missing) }, missing.length)"
          :busy="get.busy.value"
          :other="canOther"
          test="get-missing"
          @other="emit('other', refs(missing))"
          @get="(from) => get.start(refs(missing), from)"
        />
        <button
          v-if="canApply && volume.chapters.length && (!volume.file || volume.stale)"
          type="button"
          class="opens btn btn-sm btn-outline-primary py-0"
          :title="t('volumes.layout.one_tip')"
          data-test="apply-volume"
          @click="emit('apply')"
        >
          {{ t('volumes.layout.apply_one') }}
        </button>
        <button
          v-if="canFile && volume.chapters.length"
          type="button"
          class="opens btn btn-sm py-0"
          :class="volume.file && !volume.stale ? 'btn-outline-secondary' : 'btn-outline-primary'"
          :title="t('volumes.make.tip')"
          data-test="file-volume"
          @click="emit('file')"
        >
          <i class="bi bi-book me-1" />{{
            t(volume.file ? 'volumes.make.button_again' : 'volumes.make.button')
          }}
        </button>
        <button
          v-if="canManage"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0"
          data-test="edit-volume"
          @click="emit('edit')"
        >
          {{ t('volumes.edit') }}
        </button>
      </div>
    </div>
    <div class="px-2">
      <NoteBox v-for="m in volume.misplaced" :key="m.key" data-test="volume-misplaced">
        <div class="d-flex flex-wrap align-items-center gap-2">
          <span class="flex-grow-1">
            {{
              t('volumes.misplaced.line', { site: providers.name(m.site), chapter: num(m.number) })
            }}
            <template v-if="m.belongs">{{
              t('volumes.misplaced.belongs', { volume: num(m.belongs) })
            }}</template>
          </span>
          <button
            v-if="canManage"
            type="button"
            class="opens btn btn-sm btn-outline-primary py-0"
            data-test="misplaced-put"
            @click="emit('set', [{ number: m.number }])"
          >
            {{ t('volumes.misplaced.put') }}
          </button>
          <button
            v-if="canDismiss"
            type="button"
            class="btn btn-sm btn-outline-secondary py-0"
            :title="t('volumes.misplaced.dismiss_tip')"
            data-test="misplaced-dismiss"
            @click="emit('dismiss', m.key)"
          >
            {{ t('volumes.misplaced.dismiss') }}
          </button>
        </div>
      </NoteBox>
      <JobProgress
        v-if="get.busy.value"
        class="my-1"
        :part="get.job.value?.part"
        :results="get.job.value?.results"
        legend
        data-test="volume-progress"
      />
      <NoteBox v-if="get.failed.value.length" kind="danger" data-test="volume-failed">
        <div v-for="f in get.failed.value" :key="f">{{ f }}</div>
      </NoteBox>
      <UnfoldBox :open="open">
        <table class="table table-sm table-hover align-middle mb-1 mt-1">
          <thead>
            <tr class="small text-secondary">
              <th v-for="col in shownCols" :key="col.id" :class="col.class" class="fw-normal">
                <i v-if="col.icon" class="bi" :class="col.icon" :title="col.label" /><template
                  v-else
                  >{{ col.label }}</template
                >
              </th>
              <th colspan="4" class="col-fit" />
            </tr>
          </thead>
          <tbody>
            <template v-for="c in chapters" :key="`${c.number}/${c.apart ?? 0}/${c.path}`">
              <tr v-if="c.missing" class="text-secondary" data-test="volume-chapter">
                <ColumnCells :cols="shownCols">
                  <template #number>{{ num(c.number) }}</template>
                  <template #title>{{
                    c.extra ? t('volumes.extra_row') : t('volumes.not_downloaded')
                  }}</template>
                </ColumnCells>
                <td colspan="4" class="text-end">
                  <GetFromButton
                    v-if="download"
                    :manga="manga"
                    :refs="refs([c])"
                    :title="t('volumes.get.chapter', { n: num(c.number) })"
                    :disabled="get.busy.value"
                    :other="canOther"
                    test="get-chapter"
                    @other="emit('other', refs([c]))"
                    @get="(from) => get.start(refs([c]), from)"
                  />
                </td>
              </tr>
              <slot v-else name="chapter" :path="c.path">
                <tr data-test="volume-chapter">
                  <ColumnCells :cols="shownCols">
                    <template #number>{{ num(c.number) }}</template>
                    <template #title>{{ c.title }}</template>
                  </ColumnCells>
                  <td colspan="4" />
                </tr>
              </slot>
            </template>
          </tbody>
        </table>
        <button
          v-if="volume.book && !canFile"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 mb-1 me-1"
          :title="t('volumes.preview.tip')"
          data-test="preview-volume"
          @click="emit('preview')"
        >
          <i class="bi bi-eye me-1" />{{ t('volumes.preview.button') }}
        </button>
        <button
          v-if="canFile && volume.file"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 mb-1 me-1"
          :title="t('volumes.apart.tip')"
          data-test="take-apart"
          @click="emit('apart')"
        >
          <i class="bi bi-files me-1" />{{ t('volumes.apart.verb') }}
        </button>
        <button
          v-if="canManage && volume.chapters.length"
          type="button"
          class="opens btn btn-sm btn-outline-secondary py-0 mb-1"
          :title="t('volumes.move_tip')"
          data-test="set-volume-of"
          @click="emit('set', refs(volume.chapters))"
        >
          {{ t('volumes.move') }}
        </button>
      </UnfoldBox>
    </div>
  </li>
</template>

<style scoped>
/* as a table's row (table-hover) */
.volume-head {
  cursor: pointer;
  transition: background-color 0.15s;
}
.volume-head:hover,
.volume-head.open {
  background: color-mix(in srgb, var(--bs-emphasis-color) 7.5%, transparent);
}
/* narrow windows: the buttons go under it instead of squeezing it */
.title {
  flex: 1 1 12rem;
}
:deep(.languages) {
  width: max-content;
  max-width: min(26rem, 90vw);
  overflow-wrap: anywhere;
  max-height: 20rem;
  overflow-y: auto;
}
</style>
