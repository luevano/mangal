<script setup lang="ts">
import TextChips from '@/components/TextChips.vue'
import ExternalLink from '@/components/ExternalLink.vue'
import FileChip from '@/components/FileChip.vue'
import InfoTip from '@/components/InfoTip.vue'
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import client, { ok } from '@/api/client'
import { chapterFileURL } from '@/api/urls'
import type { ChapterVersion } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import TimeText from '@/components/TimeText.vue'
import VersionBadges from '@/components/VersionBadges.vue'
import VersionLabel from '@/components/VersionLabel.vue'
import { useLoad } from '@/composables/useLoad'
import { num, size } from '@/composables/format'
import { useChanges } from '@/stores/changes'
import { useProviders } from '@/stores/providers'
import {
  comparable,
  formats,
  originalAgain,
  originOf,
  pageSizes,
  pdfHelp,
  sourceOf,
  titleRest,
  versionDiff
} from '@/composables/versions'

// what a library chapter's version is (MANGA-102), the one in use unless version says
// another: its file (format, size, pages, image formats, page sizes; read from the pages'
// headers the first time, then kept), where it came from (the provider, its manga and
// chapter titles there, the chapter's page; a repack's steps and source), how it differs
// from the one in use, and the chapter's other versions
const props = defineProps<{
  open: boolean
  manga: number
  path: string
  title: string
  version?: number
  mangaTitle?: string
  canFetch?: boolean
  canLink?: boolean
}>()
const emit = defineEmits<{
  close: []
  compare: [v: ChapterVersion, base: ChapterVersion]
  original: [from: { provider: string; manga_id: string }]
  // link the chapter to the manga it came from (OriginDialog)
  link: []
}>()
const { t } = useI18n()
const changes = useChanges()
const details = useLoad(
  () =>
    props.open && props.path
      ? ok(
          client.GET('/v1/library/mangas/{id}/chapter-info', {
            params: { path: { id: props.manga }, query: { path: props.path } }
          })
        )
      : Promise.resolve(undefined),
  [() => props.open, () => props.path, () => changes.version]
)
const versions = computed(() => details.data.value?.versions ?? [])
const active = computed(() => versions.value.find((v) => v.active))
const shown = computed(() =>
  props.version ? versions.value.find((v) => v.id === props.version) : active.value
)
const others = computed(() => versions.value.filter((v) => v.id !== shown.value?.id))
// the file: the chapter's for the one in use, else its own in .versions/
const file = computed(() => {
  const d = details.data.value
  if (!d) return ''
  const v = shown.value
  return v && !v.active && v.file
    ? `${d.download.path.replace(/[^/]*$/, '')}.versions/${v.file}`
    : d.download.path
})
const info = computed(() =>
  shown.value && !shown.value.active ? shown.value.info : details.data.value?.info
)
const format = computed(() => shown.value?.format ?? details.data.value?.download.format ?? '')
// where it came from: the version's origin (a repack's source's), else the download's (the
// chapter in use is a repack whose source wasn't kept)
const origin = computed(() => {
  const d = details.data.value!.download
  const o = shown.value ? originOf(shown.value, versions.value) : undefined
  if (!o || (o.kind === 'repack' && shown.value?.active))
    return {
      provider: d.provider,
      manga: d.manga_title,
      chapter: d.chapter_title,
      number: d.chapter,
      url: d.chapter_url,
      at: d.downloaded,
      manga_id: d.manga_id,
      old_site: d.old_site,
      unlinked: d.unlinked,
      record: true
    }
  // the chapter's record knows its link, a version from elsewhere only its own manga id
  const record = o.provider === d.provider && (o.chapter_url ?? '') === (d.chapter_url ?? '')
  return {
    provider: o.provider ?? '',
    manga: o.manga_title ?? '',
    chapter: o.chapter_title ?? '',
    number: o.chapter,
    url: o.chapter_url ?? '',
    at: o.created,
    manga_id: record ? d.manga_id : o.manga_id,
    old_site: record ? d.old_site : undefined,
    unlinked: record ? d.unlinked : !o.manga_id,
    record
  }
})
const titleParts = computed(() => titleRest(origin.value.manga, props.mangaTitle))
const source = computed(() =>
  shown.value?.kind === 'repack' ? sourceOf(shown.value, versions.value) : undefined
)
const providers = useProviders()
const again = computed(() => {
  const from = originalAgain(details.data.value?.download, versions.value)
  return from && props.canFetch && shown.value?.active && !providers.offReason(from.provider)
    ? from
    : undefined
})
const diff = computed(() =>
  shown.value && active.value && !shown.value.active ? versionDiff(shown.value, active.value) : []
)
</script>

<template>
  <ModalShell
    :title="
      t(shown && !shown.active ? 'chapter.info.title_other' : 'chapter.info.title', { n: title })
    "
    :open="open"
    size="medium"
    dismissable
    data-test="chapter-info"
    @close="emit('close')"
  >
    <LoadState
      :loading="details.loading.value && !details.data.value"
      :error="details.error.value"
    />
    <template v-if="details.data.value">
      <p class="small d-flex flex-wrap gap-2 align-items-center">
        <FileChip :path="file" data-test="info-path" />
        <VersionBadges
          v-if="shown && (others.length || shown.kind === 'repack')"
          :version="shown"
          :alone="!others.length"
        />
      </p>
      <dl class="row small mb-0">
        <dt class="col-sm-3">{{ t('chapter.info.file') }}</dt>
        <dd class="col-sm-9" data-test="info-file">
          {{ format }}, {{ size(info?.size ?? shown?.size ?? 0) }}
        </dd>
        <dt class="col-sm-3">{{ t('chapter.info.pages') }}</dt>
        <dd class="col-sm-9" data-test="info-pages">
          {{ info?.pages || shown?.pages || details.data.value.download.pages
          }}<span v-if="formats(info)" class="text-secondary"> ({{ formats(info) }})</span>
          <InfoTip v-if="format === 'PDF'" :text="pdfHelp" data-test="info-pdf" />
        </dd>
        <template v-if="pageSizes(info)">
          <dt class="col-sm-3">{{ t('chapter.info.page_size') }}</dt>
          <dd class="col-sm-9">{{ pageSizes(info) }}</dd>
        </template>
        <template v-if="info?.spreads">
          <dt class="col-sm-3">{{ t('chapter.info.spreads') }}</dt>
          <dd class="col-sm-9">
            {{ t('chapter.info.spreads_n', { n: info.spreads }, info.spreads) }}
          </dd>
        </template>
        <template v-if="info?.image_bytes">
          <dt class="col-sm-3">{{ t('chapter.info.images') }}</dt>
          <dd class="col-sm-9">
            {{ t('chapter.info.uncompressed', { size: size(info.image_bytes) }) }}
          </dd>
        </template>
        <template v-if="shown?.kind === 'repack'">
          <dt class="col-sm-3">{{ t('chapter.info.steps') }}</dt>
          <dd class="col-sm-9" data-test="info-steps">
            <TextChips :items="shown.steps" :none="t('chapter.info.none')" />
          </dd>
          <dt class="col-sm-3">{{ t('chapter.info.made_from') }}</dt>
          <dd class="col-sm-9" data-test="info-source">
            <VersionLabel
              v-if="source"
              :version="source"
              :versions="versions"
              :manga-title="mangaTitle"
              :chapter-title="details.data.value.download.chapter_title"
            />
            <span v-else class="text-secondary">{{ t('chapter.info.not_kept') }}</span>
            <a
              v-if="source"
              class="btn btn-sm btn-outline-secondary py-0 ms-2"
              :href="chapterFileURL(manga, path, false, source.id)"
              data-test="info-save-original"
              ><i class="bi bi-file-earmark-arrow-down me-1" />{{
                t('chapter.info.save_original')
              }}</a
            >
            <button
              v-else-if="again"
              type="button"
              class="opens btn btn-sm btn-outline-secondary py-0 ms-2"
              :title="
                t('chapter.info.get_original_tip', { provider: providers.name(again.provider) })
              "
              data-test="info-get-original"
              @click="emit('original', again)"
            >
              <i class="bi bi-download me-1" />{{ t('chapter.info.get_original') }}
            </button>
          </dd>
        </template>
        <dt class="col-sm-3">{{ t('chapter.info.from') }}</dt>
        <dd class="col-sm-9" data-test="info-from">
          <span v-if="origin.provider" class="badge text-bg-light border fw-normal"
            ><ProviderName :id="origin.provider" data-test="info-provider"
          /></span>
          <span
            v-if="origin.old_site"
            class="ms-1 text-secondary"
            :title="
              t('chapter.info.old_site_tip', {
                site: origin.old_site,
                provider: providers.name(origin.provider)
              })
            "
            data-test="info-old-site"
            >{{ t('chapter.info.old_site', { site: origin.old_site }) }}</span
          >
          <ExternalLink
            v-else-if="origin.url"
            class="ms-1 py-0"
            :href="origin.url"
            :title="t('chapter.info.chapter_page_title')"
            >{{ t('chapter.info.chapter_page') }}</ExternalLink
          >
          · <TimeText :at="origin.at" />
        </dd>
        <dt class="col-sm-3">{{ t('chapter.info.manga_there') }}</dt>
        <dd class="col-sm-9" data-test="info-origin-manga">
          <template v-if="origin.manga"
            >{{ titleParts[0] }}<strong v-if="titleParts[1]">{{ titleParts[1] }}</strong></template
          >
          <span v-else class="text-secondary">{{ t('chapter.info.not_recorded') }}</span>
          <template v-if="origin.provider && !providers.offReason(origin.provider)">
            <span
              v-if="origin.unlinked"
              class="badge text-bg-warning ms-2"
              :title="t('chapter.info.unlinked_tip', { provider: providers.name(origin.provider) })"
              data-test="info-unlinked"
              >{{ t('chapter.info.unlinked') }}</span
            >
            <RouterLink
              v-else-if="origin.manga_id"
              class="btn btn-sm btn-outline-secondary py-0 ms-2"
              :to="{
                name: 'provider-manga',
                params: { provider: origin.provider, manga: origin.manga_id }
              }"
              target="_blank"
              :title="
                t('chapter.info.manga_page_tip', { provider: providers.name(origin.provider) })
              "
              data-test="info-manga-page"
              >{{ t('chapter.info.manga_page') }}<i class="bi bi-box-arrow-up-right ms-1"
            /></RouterLink>
            <button
              v-if="origin.record && canLink"
              type="button"
              class="opens btn btn-sm py-0 ms-1"
              :class="origin.unlinked ? 'btn-outline-primary' : 'btn-outline-secondary'"
              :title="t('chapter.info.link_tip', { provider: providers.name(origin.provider) })"
              data-test="info-link"
              @click="emit('link')"
            >
              {{ t(origin.unlinked ? 'chapter.info.link' : 'chapter.info.relink') }}
            </button>
          </template>
        </dd>
        <dt class="col-sm-3">{{ t('chapter.info.chapter_there') }}</dt>
        <dd class="col-sm-9" data-test="info-origin-chapter">
          <template v-if="origin.number !== undefined">{{ num(origin.number) }}</template
          ><template v-if="origin.chapter"
            ><template v-if="origin.number !== undefined"> · </template
            >{{ origin.chapter }}</template
          >
          <span v-if="origin.number === undefined && !origin.chapter" class="text-secondary">{{
            t('chapter.info.not_recorded')
          }}</span>
        </dd>
      </dl>
      <template v-if="diff.length && active && shown">
        <h6 class="mt-3 d-flex align-items-center gap-2">
          {{ t('chapter.info.compared') }}
          <button
            v-if="comparable(shown, active)"
            type="button"
            class="opens btn btn-sm btn-outline-secondary py-0"
            data-test="info-compare"
            @click="emit('compare', shown, active)"
          >
            {{ t('chapter.info.side_by_side') }}
          </button>
        </h6>
        <p class="small mb-0" data-test="info-diff"><TextChips :items="diff" /></p>
      </template>
      <template v-if="others.length">
        <h6 class="mt-3">{{ t('chapter.info.other_versions') }}</h6>
        <PlanRows class="mb-0" data-test="info-others">
          <PlanRow v-for="v in others" :key="v.id">
            <template #title
              ><VersionLabel
                :version="v"
                :versions="versions"
                :manga-title="mangaTitle"
                :chapter-title="details.data.value.download.chapter_title"
            /></template>
            <template #badges><VersionBadges :version="v" /></template>
          </PlanRow>
        </PlanRows>
      </template>
    </template>
  </ModalShell>
</template>
