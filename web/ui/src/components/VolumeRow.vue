<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { coverFileURL } from '@/api/urls'
import type { VolumeChapter, VolumeChapterRef, VolumeEntry } from '@/api/schemas'
import CoverImg from '@/components/CoverImg.vue'
import FileChip from '@/components/FileChip.vue'
import GoToRow from '@/components/GoToRow.vue'
import JobProgress from '@/components/JobProgress.vue'
import UnfoldBox from '@/components/UnfoldBox.vue'
import { type DownloadChapters, useChapterDownload } from '@/composables/chapterDownload'
import { num, size } from '@/composables/format'
import { numberRanges } from '@/composables/leftOut'

const { t } = useI18n()

// one volume of a library manga: a click opens its chapters, each to read or, when it's
// missing, to download; the missing ones are got in place, all at once or one by one
const props = defineProps<{
  manga: number
  volume: VolumeEntry
  canManage?: boolean
  canApply?: boolean
  // its file can be made, changed or taken apart
  canFile?: boolean
  download?: DownloadChapters
}>()
const emit = defineEmits<{
  edit: []
  apply: []
  preview: []
  file: []
  apart: []
  set: [chapters: VolumeChapterRef[]]
}>()
const get = useChapterDownload(() => props.download)
const open = ref(false)

const missing = computed(() => props.volume.missing ?? [])
const chapters = computed(() =>
  [
    ...props.volume.chapters.map((c) => ({ ...c, missing: false })),
    ...missing.value.map((c) => ({ ...c, missing: true }) as VolumeChapter & { missing: boolean })
  ].sort((a, b) => a.number - b.number || (a.apart ?? 0) - (b.apart ?? 0))
)
const numbers = (list: { number: number }[]) => numberRanges(list.map((c) => c.number))
const refs = (list: VolumeChapterRef[]) =>
  list.map(({ number, apart }) => (apart ? { number, apart } : { number }) as VolumeChapterRef)
</script>

<template>
  <li class="list-group-item px-2 py-1" data-test="volume">
    <div class="d-flex align-items-center gap-2">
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
      <button
        type="button"
        class="btn btn-sm p-0 border-0 text-start min-w-0 flex-grow-1"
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
        <span class="d-flex flex-wrap align-items-center gap-1">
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
          <span v-if="volume.file?.packed" class="badge text-bg-secondary">{{
            t('volumes.packed')
          }}</span>
          <span
            v-if="volume.stale"
            class="badge text-bg-warning"
            :title="t('volumes.stale_tip')"
            data-test="volume-stale"
            >{{ t('volumes.stale') }}</span
          >
          <span v-if="volume.size" class="text-secondary small">{{ size(volume.size) }}</span>
        </span>
      </button>
      <div class="d-flex flex-wrap justify-content-end gap-1 flex-shrink-0">
        <button
          v-if="download && missing.length"
          type="button"
          class="btn btn-sm btn-outline-primary py-0"
          :title="t('volumes.get.tip', { chapters: numbers(missing) }, missing.length)"
          :disabled="get.busy.value"
          data-test="get-missing"
          @click="get.start(refs(missing))"
        >
          <span v-if="get.busy.value" class="spinner-border spinner-border-sm me-1" />
          <i v-else class="bi bi-download me-1" />{{
            volume.chapters.length ? t('volumes.get.missing') : t('volumes.get.all')
          }}
        </button>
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
    <FileChip v-if="volume.file" :path="volume.file.file" />
    <JobProgress
      v-if="get.busy.value"
      class="my-1"
      :part="get.job.value?.part"
      :results="get.job.value?.results"
      legend
      data-test="volume-progress"
    />
    <div
      v-if="get.failed.value.length"
      class="alert alert-danger py-1 px-2 my-1"
      data-test="volume-failed"
    >
      <div v-for="f in get.failed.value" :key="f">{{ f }}</div>
    </div>
    <UnfoldBox :open="open">
      <table class="table table-sm align-middle mb-1 mt-1">
        <tbody>
          <GoToRow
            v-for="c in chapters"
            :key="`${c.number}/${c.apart ?? 0}/${c.path}`"
            :to="
              c.missing
                ? undefined
                : { name: 'read-library', params: { id: manga }, query: { path: c.path } }
            "
            :label="t('volumes.read', { n: num(c.number) })"
            data-test="volume-chapter"
          >
            <td class="col-fit" :class="{ 'text-secondary': c.missing }">{{ num(c.number) }}</td>
            <td class="text-break" :class="{ 'text-secondary': c.missing }">
              {{ c.missing ? t('volumes.not_downloaded') : c.title }}
            </td>
            <td class="col-fit text-end text-secondary">
              <button
                v-if="c.missing && download"
                type="button"
                class="btn btn-sm btn-outline-primary py-0"
                :title="t('volumes.get.chapter', { n: num(c.number) })"
                :aria-label="t('volumes.get.chapter', { n: num(c.number) })"
                :disabled="get.busy.value"
                data-test="get-chapter"
                @click.stop="get.start(refs([c]))"
              >
                <i class="bi bi-download" />
              </button>
              <template v-else-if="!c.missing">{{ size(c.size) }}</template>
            </td>
          </GoToRow>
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
  </li>
</template>
