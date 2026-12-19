<script setup lang="ts">
import ExternalLink from '@/components/ExternalLink.vue'
import FileChip from '@/components/FileChip.vue'
import InfoTip from '@/components/InfoTip.vue'
import { computed } from 'vue'
import client, { ok } from '@/api/client'
import type { ChapterVersion } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import TimeText from '@/components/TimeText.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import { useLoad } from '@/composables/useLoad'
import { num, size } from '@/composables/format'
import { comparable, formats, originOf, pageSizes, pdfHelp, sourceOf, titleRest, versionDiff, versionLabel } from '@/composables/versions'
import { useProviders } from '@/stores/providers'

// what a library chapter's version is (MANGA-102), the one in use unless version says
// another: its file (format, size, pages, image formats, page sizes; read from the pages'
// headers the first time, then kept), where it came from (the provider, its manga and
// chapter titles there, the chapter's page; a repack's steps and source), how it differs
// from the one in use, and the chapter's other versions
const props = defineProps<{ open: boolean; manga: number; path: string; title: string; version?: number; mangaTitle?: string }>()
const emit = defineEmits<{ close: []; compare: [v: ChapterVersion, base: ChapterVersion] }>()
const providerName = useProviders().name
const details = useLoad(
  () => (props.open && props.path ? ok(client.GET('/v1/library/mangas/{id}/chapter-info', { params: { path: { id: props.manga }, query: { path: props.path } } })) : Promise.resolve(undefined)),
  [() => props.open, () => props.path]
)
const versions = computed(() => details.data.value?.versions ?? [])
const active = computed(() => versions.value.find((v) => v.active))
const shown = computed(() => (props.version ? versions.value.find((v) => v.id === props.version) : active.value))
const others = computed(() => versions.value.filter((v) => v.id !== shown.value?.id))
// the file: the chapter's for the one in use, else its own in .versions/
const file = computed(() => {
  const d = details.data.value
  if (!d) return ''
  const v = shown.value
  return v && !v.active && v.file ? `${d.download.path.replace(/[^/]*$/, '')}.versions/${v.file}` : d.download.path
})
const info = computed(() => (shown.value && !shown.value.active ? shown.value.info : details.data.value?.info))
const format = computed(() => shown.value?.format ?? details.data.value?.download.format ?? '')
// where it came from: the version's origin (a repack's source's), else the download's
const origin = computed(() => {
  const d = details.data.value!.download
  const o = shown.value ? originOf(shown.value, versions.value) : undefined
  if (!o) return { provider: d.provider, manga: d.manga_title, chapter: d.chapter_title, number: d.chapter, url: d.chapter_url, at: d.downloaded }
  return { provider: o.provider ?? '', manga: o.manga_title ?? '', chapter: o.chapter_title ?? '', number: o.chapter, url: o.chapter_url ?? '', at: o.created }
})
const titleParts = computed(() => titleRest(origin.value.manga, props.mangaTitle))
const source = computed(() => (shown.value?.kind === 'repack' ? sourceOf(shown.value, versions.value) : undefined))
const diff = computed(() => (shown.value && active.value && !shown.value.active ? versionDiff(shown.value, active.value) : []))
</script>

<template>
  <ModalShell :title="`Chapter ${title}${shown && !shown.active ? ', another version' : ''}`" :open="open" size="lg" dismissable data-test="chapter-info" @close="emit('close')">
    <LoadState :loading="details.loading.value && !details.data.value" :error="details.error.value" />
    <template v-if="details.data.value">
      <p class="small d-flex flex-wrap gap-2 align-items-center">
        <FileChip :path="file" data-test="info-path" />
        <VersionBadges v-if="shown && versions.length > 1" :version="shown" />
      </p>
      <dl class="row small mb-0">
        <dt class="col-sm-3">File</dt>
        <dd class="col-sm-9" data-test="info-file">{{ format }}, {{ size(info?.size ?? shown?.size ?? 0) }}</dd>
        <dt class="col-sm-3">Pages</dt>
        <dd class="col-sm-9" data-test="info-pages">
          {{ info?.pages || shown?.pages || details.data.value.download.pages }}<span v-if="formats(info)" class="text-secondary"> ({{ formats(info) }})</span>
          <InfoTip v-if="format === 'PDF'" :text="pdfHelp" data-test="info-pdf" />
        </dd>
        <template v-if="pageSizes(info)">
          <dt class="col-sm-3">Page size</dt>
          <dd class="col-sm-9">{{ pageSizes(info) }}</dd>
        </template>
        <template v-if="info?.spreads">
          <dt class="col-sm-3">Spreads</dt>
          <dd class="col-sm-9">{{ info.spreads }} pages wider than tall</dd>
        </template>
        <template v-if="info?.image_bytes">
          <dt class="col-sm-3">Images</dt>
          <dd class="col-sm-9">{{ size(info.image_bytes) }} uncompressed</dd>
        </template>
        <template v-if="shown?.kind === 'repack'">
          <dt class="col-sm-3">Steps</dt>
          <dd class="col-sm-9" data-test="info-steps">{{ shown.steps?.join(', ') || 'none' }}</dd>
          <dt class="col-sm-3">Made from</dt>
          <dd class="col-sm-9" data-test="info-source">
            <template v-if="source">{{ versionLabel(source, providerName) }}</template>
            <span v-else class="text-secondary">a version not kept</span>
          </dd>
        </template>
        <dt class="col-sm-3">From</dt>
        <dd class="col-sm-9" data-test="info-from">
          <ProviderName v-if="origin.provider" :id="origin.provider" icon data-test="info-provider" />
          <ExternalLink v-if="origin.url" class="ms-1 py-0" :href="origin.url" title="The chapter on its site">Chapter page</ExternalLink>
          · <TimeText :at="origin.at" />
        </dd>
        <dt class="col-sm-3">Manga there</dt>
        <dd class="col-sm-9" data-test="info-origin-manga">
          <template v-if="origin.manga">{{ titleParts[0] }}<strong v-if="titleParts[1]">{{ titleParts[1] }}</strong></template>
          <span v-else class="text-secondary">not recorded</span>
        </dd>
        <dt class="col-sm-3">Chapter there</dt>
        <dd class="col-sm-9" data-test="info-origin-chapter">
          <template v-if="origin.number !== undefined">{{ num(origin.number) }}</template
          ><template v-if="origin.chapter"><template v-if="origin.number !== undefined"> · </template>{{ origin.chapter }}</template>
          <span v-if="origin.number === undefined && !origin.chapter" class="text-secondary">not recorded</span>
        </dd>
      </dl>
      <template v-if="diff.length && active && shown">
        <h6 class="mt-3 d-flex align-items-center gap-2">
          Compared to the one in use
          <button v-if="comparable(shown, active)" type="button" class="opens btn btn-sm btn-outline-secondary py-0" data-test="info-compare" @click="emit('compare', shown, active)">Side by side</button>
        </h6>
        <p class="small mb-0" data-test="info-diff">{{ diff.join(' · ') }}</p>
      </template>
      <template v-if="others.length">
        <h6 class="mt-3">Other versions</h6>
        <PlanRows class="mb-0" data-test="info-others">
          <PlanRow v-for="v in others" :key="v.id" :title="versionLabel(v, providerName)">
            <template #badges>
              <VersionBadges :version="v" />
              <span class="badge text-bg-light border">{{ v.format }}</span>
              <span class="badge text-bg-light border">{{ size(v.size) }}</span>
              <span v-if="v.pages" class="badge text-bg-light border">{{ num(v.pages) }} pages</span>
            </template>
          </PlanRow>
        </PlanRows>
      </template>
    </template>
  </ModalShell>
</template>
