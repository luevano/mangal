<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import type { ChapterVersion, LibraryChapter } from '@/api/schemas'
import { change } from '@/api/changes'
import ProviderName from '@/components/ProviderName.vue'
import RowTools from '@/components/RowTools.vue'
import TimeText from '@/components/TimeText.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionTitle from '@/components/VersionTitle.vue'
import { num, size } from '@/composables/format'
import { comparable, originOf, pdfHelp } from '@/composables/versions'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

// one of a chapter's versions that isn't in use, as a row under the chapter's (MANGA-102):
// the chapter table's columns, its tools grouped as a chapter's: [info] [read it] [use it]
// [repack from it, compare with the one in use] [delete it]
const props = defineProps<{ version: ChapterVersion; versions: ChapterVersion[]; chapter: LibraryChapter; manga: number; mangaTitle?: string; select?: boolean }>()
const emit = defineEmits<{ info: []; repack: []; compare: [active: ChapterVersion] }>()
const st = useStatus()
const plan = usePlan()
const router = useRouter()
const active = computed(() => props.versions.find((v) => v.active))
const provider = computed(() => originOf(props.version, props.versions).provider)
const number = computed(() => num(props.chapter.download.chapter))
const isPDF = computed(() => props.version.format.toUpperCase() === 'PDF')

function read() {
  router.push({ name: 'read-library', params: { id: props.manga }, query: { path: props.chapter.download.path, version: String(props.version.id) } })
}
function use() {
  plan.open({ title: `Use another version of chapter ${number.value}`, verb: 'Use', run: change('POST', `/library/mangas/${props.manga}/versions/use`, { version: props.version.id }) })
}
function remove() {
  plan.open({ title: `Delete a version of chapter ${number.value}`, verb: 'Delete', run: change('POST', `/library/mangas/${props.manga}/versions/delete`, { version: props.version.id }) })
}
</script>

<template>
  <tr class="version-row" data-test="version-row">
    <td v-if="select"></td>
    <td class="text-secondary text-end">└</td>
    <td>
      <VersionTitle :version="version" :versions="versions" :manga-title="mangaTitle" :chapter-title="chapter.download.chapter_title" />
      <VersionBadges class="ms-1" :version="version" />
    </td>
    <td class="d-none d-sm-table-cell"></td>
    <td class="d-none d-md-table-cell small"><ProviderName v-if="provider" :id="provider" icon data-test="version-provider" /></td>
    <td class="d-none d-md-table-cell small">{{ version.format }}</td>
    <td class="d-none d-md-table-cell small text-nowrap">{{ version.size ? size(version.size) : '' }}</td>
    <td class="d-none d-lg-table-cell small"><TimeText :at="version.created" /></td>
    <td></td>
    <RowTools>
      <span v-if="st.allows('GET /v1/library/mangas/{id}/chapter-info')"><button class="btn btn-sm btn-link py-0" title="Info: the file, where it came from, how it differs" data-test="version-info" @click="emit('info')"><i class="bi bi-info-circle" /></button></span>
      <span><button class="btn btn-sm btn-link py-0" title="Read this version (the chapter stays as it is)" data-test="read-version" @click="read"><i class="bi bi-book" /></button></span>
      <span v-if="st.allows('POST /v1/library/mangas/{id}/versions/use')"><button class="opens btn btn-sm btn-link py-0" title="Use this version: it becomes the chapter's file, the one in use is kept here" data-test="use-version" @click="use"><i class="bi bi-arrow-up-square" /></button></span>
      <span>
        <button v-if="st.allows('POST /v1/library/mangas/{id}/repack')" class="opens btn btn-sm btn-link py-0" :disabled="isPDF" :title="isPDF ? pdfHelp : 'Repack from this version'" data-test="repack-version" @click="emit('repack')"><i class="bi bi-scissors" /></button>
        <button class="opens btn btn-sm btn-link py-0" :disabled="!comparable(version, active)" :title="comparable(version, active) ? 'Compare with the one in use, side by side' : pdfHelp" data-test="compare-version" @click="emit('compare', active!)"><i class="bi bi-layout-split" /></button>
      </span>
      <span v-if="st.allows('POST /v1/library/mangas/{id}/versions/delete')"><button class="opens btn btn-sm btn-link text-danger py-0" title="Delete this version (to the trash)" data-test="delete-version" @click="remove"><i class="bi bi-trash" /></button></span>
    </RowTools>
  </tr>
</template>

<style scoped>
.version-row td {
  border-top: 0;
}
</style>
