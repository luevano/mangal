<script setup lang="ts">
import ExternalLink from '@/components/ExternalLink.vue'
import FileChip from '@/components/FileChip.vue'
import InfoTip from '@/components/InfoTip.vue'
import { computed } from 'vue'
import client, { ok } from '@/api/client'
import LoadState from '@/components/LoadState.vue'
import ModalShell from '@/components/ModalShell.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import TimeText from '@/components/TimeText.vue'
import { useLoad } from '@/composables/useLoad'
import { num, size } from '@/composables/format'
import { formats, pageSizes, pdfHelp, versionDiff, versionLabel } from '@/composables/versions'
import { useProviders } from '@/stores/providers'

// what a library chapter is (MANGA-102): its file (format, size, pages, image formats,
// page sizes; read from the pages' headers the first time, then kept), where it's from,
// what was done to it and its versions
const props = defineProps<{ open: boolean; manga: number; path: string; title: string }>()
const emit = defineEmits<{ close: [] }>()
const providerName = useProviders().name
const details = useLoad(
  () => (props.open && props.path ? ok(client.GET('/v1/library/mangas/{id}/chapter-info', { params: { path: { id: props.manga }, query: { path: props.path } } })) : Promise.resolve(undefined)),
  [() => props.open, () => props.path]
)
const active = computed(() => details.data.value?.versions?.find((v) => v.active))
const others = computed(() => details.data.value?.versions?.filter((v) => !v.active) ?? [])

</script>

<template>
  <ModalShell :title="`Chapter ${title}`" :open="open" size="lg" dismissable data-test="chapter-info" @close="emit('close')">
    <LoadState :loading="details.loading.value && !details.data.value" :error="details.error.value" />
    <template v-if="details.data.value">
      <p class="small"><FileChip :path="details.data.value.download.path" /></p>
      <dl class="row small mb-0">
        <dt class="col-sm-3">File</dt>
        <dd class="col-sm-9" data-test="info-file">{{ details.data.value.download.format }}, {{ size(details.data.value.info.size) }}</dd>
        <dt class="col-sm-3">Pages</dt>
        <dd class="col-sm-9" data-test="info-pages">
          {{ details.data.value.info.pages || details.data.value.download.pages }}<span v-if="formats(details.data.value.info)" class="text-secondary"> ({{ formats(details.data.value.info) }})</span>
          <InfoTip v-if="details.data.value.download.format === 'PDF'" :text="pdfHelp" data-test="info-pdf" />
        </dd>
        <template v-if="pageSizes(details.data.value.info)">
          <dt class="col-sm-3">Page size</dt>
          <dd class="col-sm-9">{{ pageSizes(details.data.value.info) }}</dd>
        </template>
        <template v-if="details.data.value.info.spreads">
          <dt class="col-sm-3">Spreads</dt>
          <dd class="col-sm-9">{{ details.data.value.info.spreads }} pages wider than tall</dd>
        </template>
        <template v-if="details.data.value.info.image_bytes">
          <dt class="col-sm-3">Images</dt>
          <dd class="col-sm-9">{{ size(details.data.value.info.image_bytes) }} uncompressed</dd>
        </template>
        <dt class="col-sm-3">From</dt>
        <dd class="col-sm-9">
          <ProviderName :id="details.data.value.download.provider" />
          <ExternalLink v-if="details.data.value.download.chapter_url" class="ms-1 py-0" :href="details.data.value.download.chapter_url" title="The chapter on its site" />
          · <TimeText :at="details.data.value.download.downloaded" />
        </dd>
        <template v-if="active && active.kind !== 'original'">
          <dt class="col-sm-3">In use</dt>
          <dd class="col-sm-9" data-test="info-active">{{ versionLabel(active, providerName) }}</dd>
        </template>
      </dl>
      <template v-if="others.length">
        <h6 class="mt-3">Other versions</h6>
        <PlanRows class="mb-0" data-test="info-others">
          <PlanRow v-for="v in others" :key="v.id" :title="versionLabel(v, providerName)">
            <template #badges>
              <span class="badge text-bg-light border">{{ v.format }}</span>
              <span class="badge text-bg-light border">{{ size(v.size) }}</span>
              <span v-if="v.pages" class="badge text-bg-light border">{{ num(v.pages) }} pages</span>
            </template>
            <div v-if="versionDiff(v, active).length" class="text-secondary">{{ versionDiff(v, active).join(' · ') }}</div>
          </PlanRow>
        </PlanRows>
      </template>
    </template>
  </ModalShell>
</template>
