<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { ChapterVersion, LibraryChapter } from '@/api/schemas'
import { chapterFileURL } from '@/api/urls'
import ChapterNumber from '@/components/ChapterNumber.vue'
import ColumnCells from '@/components/ColumnCells.vue'
import FileChip from '@/components/FileChip.vue'
import FileFormat from '@/components/FileFormat.vue'
import InFileBadge from '@/components/InFileBadge.vue'
import InfoTip from '@/components/InfoTip.vue'
import ProviderName from '@/components/ProviderName.vue'
import ReadMark from '@/components/ReadMark.vue'
import RowTools from '@/components/RowTools.vue'
import SelectBox from '@/components/SelectBox.vue'
import SizeWithVersions from '@/components/SizeWithVersions.vue'
import TimeText from '@/components/TimeText.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionToggle from '@/components/VersionToggle.vue'
import { chapterCells } from '@/composables/chapterColumns'
import { num } from '@/composables/format'
import { chapter } from '@/composables/markReads'
import type { ColumnDef } from '@/composables/useColumns'
import type { useSelection } from '@/composables/useSelection'
import { baseOf, comparable, originOf, pdfHelp } from '@/composables/versions'
import { useStatus } from '@/stores/status'

// a downloaded chapter of a library manga: its row in the chapters table and, inVolume, in
// its volume's (without what changes its file)
const props = defineProps<{
  c: LibraryChapter
  manga: number
  cols: ColumnDef[]
  versions: ChapterVersion[]
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  sel?: ReturnType<typeof useSelection<any>>
  open?: boolean
  // the volume column is hidden: said elsewhere
  noVolume?: boolean
  inVolume?: boolean
  canMark?: boolean
  canFetch?: boolean
  busy?: boolean
}>()
// show: it in the other tab
const emit = defineEmits<{
  read: []
  info: []
  mark: [which: string, unread: boolean]
  toggle: []
  use: []
  repack: []
  fetch: []
  delete: []
  show: []
}>()
const { t } = useI18n()
const st = useStatus()
const volume = computed(() => props.c.volume ?? 0)
const which = computed(() => chapter(props.c.download.volume, props.c.download.chapter))
// its file is gone (a scan kept it for its other versions)
const gone = computed(() => !!props.c.download.gone)
const active = computed(() => props.versions.find((v) => v.active))
const others = computed(() => props.versions.filter((v) => !v.active))
// where its file in use came from (its record's when the original of a repack wasn't kept)
const provider = computed(
  () =>
    (active.value && originOf(active.value, props.versions).provider) || props.c.download.provider
)
const pdfActive = computed(() => {
  const a = active.value
  const b = baseOf(props.versions)
  return a?.kind === 'repack' && !!b && b.id !== a.id && !comparable(a, b)
})
const canShow = computed(() => st.allows('GET /v1/library/mangas/{id}/volumes'))
const baseName = (path: string) => path.slice(path.lastIndexOf('/') + 1)
</script>

<template>
  <tr
    :class="{
      'table-active': sel?.selected.value.has(c.download.path),
      'text-secondary': gone
    }"
    :data-path="c.download.path"
    :data-test="gone ? 'gone-row' : inVolume ? 'volume-chapter' : undefined"
  >
    <td v-if="sel">
      <SelectBox data-test="select-chapter" :sel="sel" :row="c" />
    </td>
    <ColumnCells
      :cols="cols"
      :cell-class="{
        ...chapterCells,
        number: { 'tree-root': open && others.length }
      }"
    >
      <template #number
        ><ChapterNumber :number="c.download.chapter" :volume="noVolume ? undefined : volume"
      /></template>
      <template #title>
        <span v-if="gone">{{ c.download.chapter_title }}</span>
        <a v-else href="#" class="text-decoration-none" @click.prevent="emit('read')">{{
          c.download.chapter_title
        }}</a>
        <span
          v-if="gone"
          class="badge text-bg-warning ms-1"
          :title="t('library.versions.file_gone_tip')"
          data-test="file-gone"
          >{{ t('library.versions.file_gone') }}</span
        >
        <InFileBadge
          v-if="volume && noVolume"
          :volume="volume"
          :in-file="c.in_file"
          :packed="c.packed"
          :to="canShow ? (inVolume ? 'chapters' : 'volumes') : undefined"
          @show="emit('show')"
        />
        <VersionToggle
          v-if="others.length && !inVolume"
          :count="others.length"
          :open="open"
          :controls="others.map((v) => `version-${v.id}`).join(' ')"
          @toggle="emit('toggle')"
        />
        <VersionBadges
          v-if="active && ((others.length && !inVolume) || active.kind === 'repack')"
          class="ms-1"
          :version="active"
          :alone="inVolume || !others.length"
        />
        <InfoTip v-if="pdfActive" :text="pdfHelp" data-test="active-version-pdf" />
      </template>
      <template #volume
        >{{ volume ? num(volume) : ''
        }}<InFileBadge
          v-if="volume"
          :volume="volume"
          :in-file="c.in_file"
          :packed="c.packed"
          :to="canShow ? 'volumes' : undefined"
          @show="emit('show')"
      /></template>
      <template #provider><ProviderName :id="provider" data-test="chapter-provider" /></template>
      <template #format
        ><FileFormat :format="c.download.format" :page-format="c.download.page_format"
      /></template>
      <template #size
        ><span data-test="chapter-size"
          ><SizeWithVersions
            :size="c.download.size"
            :all="others.reduce((n, v) => n + v.size, c.download.size ?? 0)"
            :others="others.length" /></span
      ></template>
      <template #downloaded><TimeText :at="c.download.downloaded" /></template>
      <template #read
        ><ReadMark :reads="c.reads" :last="c.last_read" :reading="c.reading"
      /></template>
      <template #pages>{{ c.download.pages || '' }}</template>
      <template #versions>{{ others.length || '' }}</template>
      <template #last_read><TimeText v-if="c.last_read" :at="c.last_read" /></template>
      <template #file
        ><FileChip :path="c.download.path" :title="c.download.path">{{
          baseName(c.download.path)
        }}</FileChip></template
      >
    </ColumnCells>
    <RowTools>
      <template #info
        ><button
          v-if="st.allows('GET /v1/library/mangas/{id}/chapter-info')"
          class="btn btn-sm btn-link py-0"
          :title="t('library.chapters.info')"
          data-test="chapter-info-button"
          @click="emit('info')"
        >
          <i class="bi bi-info-circle" /></button
      ></template>
      <template #read>
        <button
          class="btn btn-sm btn-link py-0"
          :title="t('library.chapters.read')"
          data-test="read-chapter"
          :disabled="gone"
          @click="emit('read')"
        >
          <i class="bi bi-book" />
        </button>
        <template v-if="canMark">
          <button
            class="btn btn-sm btn-link py-0"
            :title="c.reads ? t('library.chapters.mark_unread') : t('library.chapters.mark_read')"
            data-test="mark-chapter"
            :disabled="busy"
            @click="emit('mark', which, !!c.reads)"
          >
            <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
          </button>
          <button
            class="btn btn-sm btn-link py-0"
            :title="t('library.chapters.mark_up_to', { n: num(c.download.chapter) })"
            data-test="mark-up-to"
            :disabled="busy"
            @click="emit('mark', `-${which}`, false)"
          >
            <i class="bi bi-check2-all" />
          </button>
        </template>
      </template>
      <template v-if="gone && !inVolume" #file>
        <button
          v-if="st.allows('POST /v1/library/delete')"
          class="opens btn btn-sm btn-outline-secondary py-0"
          data-test="use-version"
          @click="emit('use')"
        >
          {{ t('library.versions.use_version') }}
        </button>
      </template>
      <template v-else-if="!inVolume" #file>
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/repack')"
          class="opens btn btn-sm btn-link py-0"
          :title="t('library.chapters.repack_row')"
          data-test="repack-chapter"
          @click="emit('repack')"
        >
          <i class="bi bi-scissors" />
        </button>
        <a
          class="btn btn-sm btn-link py-0"
          :title="t('library.chapters.save')"
          data-test="save-chapter"
          :href="chapterFileURL(manga, c.download.path)"
          ><i class="bi bi-file-earmark-arrow-down"
        /></a>
        <button
          v-if="canFetch"
          class="opens btn btn-sm btn-link py-0"
          :title="t('library.chapters.fetch_row')"
          data-test="fetch-version-chapter"
          @click="emit('fetch')"
        >
          <i class="bi bi-layers" />
        </button>
      </template>
      <template v-if="!inVolume" #delete
        ><button
          v-if="st.allows('POST /v1/library/delete')"
          class="btn btn-sm btn-link text-danger py-0"
          :title="t('library.chapters.delete')"
          data-test="delete-chapter"
          @click="emit('delete')"
        >
          <i class="bi bi-trash" /></button
      ></template>
    </RowTools>
  </tr>
</template>
