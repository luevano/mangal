<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import type { ChapterVersion, LibraryChapter } from '@/api/schemas'
import { change } from '@/api/changes'
import { chapterFileURL } from '@/api/urls'
import FileFormat from '@/components/FileFormat.vue'
import ProviderName from '@/components/ProviderName.vue'
import RowTools from '@/components/RowTools.vue'
import ColumnCells from '@/components/ColumnCells.vue'
import type { ColumnDef } from '@/composables/useColumns'
import TimeText from '@/components/TimeText.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionTitle from '@/components/VersionTitle.vue'
import { num, size } from '@/composables/format'
import { comparable, originOf, pdfHelp } from '@/composables/versions'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

// one of a chapter's versions that isn't in use, as a branch under the chapter's row
// (MANGA-102): the chapter table's columns (cols: the ones shown, in their order), its tools in the chapter's groups: [info] [read it, use it]
// [repack from it, save its file, compare with the one in use] [delete it]
const props = defineProps<{
  version: ChapterVersion
  versions: ChapterVersion[]
  chapter: LibraryChapter
  manga: number
  mangaTitle?: string
  select?: boolean
  last?: boolean
  cols: ColumnDef[]
}>()
const emit = defineEmits<{ info: []; repack: []; compare: [active: ChapterVersion] }>()
const { t } = useI18n()
const st = useStatus()
const plan = usePlan()
const router = useRouter()
const active = computed(() => props.versions.find((v) => v.active))
const provider = computed(() => originOf(props.version, props.versions).provider)
const number = computed(() => num(props.chapter.download.chapter))
// its facts are grey: the chapter's row is the main one
const grey = 'small text-secondary text-nowrap'
const cellClass = computed(() => ({
  number: { 'tree-branch': true, 'tree-last': props.last },
  title: 'version-title-cell',
  provider: grey,
  format: grey,
  size: grey,
  downloaded: grey,
  pages: grey
}))
const isPDF = computed(() => props.version.format.toUpperCase() === 'PDF')

function read() {
  router.push({
    name: 'read-library',
    params: { id: props.manga },
    query: { path: props.chapter.download.path, version: String(props.version.id) }
  })
}
function use() {
  // the chapter's file is gone: this version takes its place (the delete's takeover)
  if (props.chapter.download.gone) {
    const body = {
      manga: props.manga,
      chapter: props.chapter.download.path,
      version: props.version.id
    }
    plan.open({
      title: t('versions.use_title', { n: number.value }),
      verb: t('plan.verb.use'),
      run: change('POST', '/library/delete', body),
      choice: body
    })
    return
  }
  plan.open({
    title: t('versions.use_title', { n: number.value }),
    verb: t('plan.verb.use'),
    run: change('POST', `/library/mangas/${props.manga}/versions/use`, {
      version: props.version.id
    })
  })
}
function remove() {
  plan.open({
    title: t('versions.delete_title', { n: number.value }),
    verb: t('plan.verb.delete'),
    run: change('POST', `/library/mangas/${props.manga}/versions/delete`, {
      version: props.version.id
    })
  })
}
</script>

<template>
  <tr class="version-row" data-test="version-row">
    <td v-if="select"></td>
    <ColumnCells :cols="cols" :cell-class="cellClass">
      <template #title>
        <VersionTitle
          :version="version"
          :versions="versions"
          :manga-title="mangaTitle"
          :chapter-title="chapter.download.chapter_title"
        />
        <VersionBadges class="ms-1" :version="version" />
      </template>
      <template #provider
        ><ProviderName v-if="provider" :id="provider" icon data-test="version-provider"
      /></template>
      <template #format
        ><FileFormat :format="version.format" :page-format="version.page_format"
      /></template>
      <template #size>{{ version.size ? size(version.size) : '' }}</template>
      <template #downloaded><TimeText :at="version.created" /></template>
      <template #pages>{{ version.pages || '' }}</template>
    </ColumnCells>
    <RowTools>
      <template #info
        ><button
          v-if="st.allows('GET /v1/library/mangas/{id}/chapter-info')"
          class="btn btn-sm btn-link py-0"
          :title="t('versions.info')"
          data-test="version-info"
          @click="emit('info')"
        >
          <i class="bi bi-info-circle" /></button
      ></template>
      <template #read>
        <button
          class="btn btn-sm btn-link py-0"
          :title="t('versions.read')"
          data-test="read-version"
          @click="read"
        >
          <i class="bi bi-book" />
        </button>
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/versions/use')"
          class="opens btn btn-sm btn-link py-0"
          :title="t('versions.use')"
          data-test="use-version"
          @click="use"
        >
          <i class="bi bi-arrow-up-square" />
        </button>
      </template>
      <template #file>
        <button
          v-if="st.allows('POST /v1/library/mangas/{id}/repack')"
          class="opens btn btn-sm btn-link py-0"
          :disabled="isPDF"
          :title="isPDF ? pdfHelp : t('versions.repack')"
          data-test="repack-version"
          @click="emit('repack')"
        >
          <i class="bi bi-scissors" />
        </button>
        <a
          class="btn btn-sm btn-link py-0"
          :title="t('versions.save')"
          data-test="save-version"
          :href="chapterFileURL(manga, chapter.download.path, false, version.id)"
          ><i class="bi bi-file-earmark-arrow-down"
        /></a>
        <button
          class="opens btn btn-sm btn-link py-0"
          :disabled="!comparable(version, active)"
          :title="comparable(version, active) ? t('versions.compare_tip') : pdfHelp"
          data-test="compare-version"
          @click="emit('compare', active!)"
        >
          <i class="bi bi-layout-split" />
        </button>
      </template>
      <template #delete
        ><button
          v-if="st.allows('POST /v1/library/mangas/{id}/versions/delete')"
          class="btn btn-sm btn-link text-danger py-0"
          :title="t('versions.delete')"
          data-test="delete-version"
          @click="remove"
        >
          <i class="bi bi-trash" /></button
      ></template>
    </RowTools>
  </tr>
</template>
