<script setup lang="ts">
import ProviderName from '@/components/ProviderName.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import FileChip from '@/components/FileChip.vue'
import HelpText from '@/components/HelpText.vue'
import MemoryLine from './MemoryLine.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { chapterNumber, type FillPlan } from './types'
import { stepBadges } from '@/composables/processing'
import { pdfHelp } from '@/composables/versions'

type Chapter = FillPlan['found'][number]

// getting chapters from another provider (kinds fill and version-fetch, the API's FillPlan):
// per chapter this chapter → the other provider's, the ones it doesn't have, the ones here
const props = defineProps<{ detail: FillPlan; versions?: boolean }>()
const title = (c: Chapter) => `Chapter ${chapterNumber(c.number)}${c.title ? ` “${c.title}”` : ''}`
const from = () => props.detail.from ?? ''
</script>

<template>
  <PlanCounts
    :parts="[
      `${detail.found.length} to get`,
      detail.not_found.length && `${detail.not_found.length} not there`,
      detail.downloaded.length && `${detail.downloaded.length} here already`
    ]"
  />
  <div class="small mb-2 d-flex flex-wrap gap-1 align-items-center" data-test="fetch-from">
    <span class="text-secondary">From</span> <ProviderName v-if="from()" :id="from()" icon />
    <span v-if="detail.from_manga_title">“{{ detail.from_manga_title }}”</span>
    <template v-if="!versions && detail.folder"><span class="text-secondary">into</span> <FileChip :path="detail.folder" /></template>
    <!-- a download's: what the server will do (the manga's processing, else the default) -->
    <DownloadProcessingBadge v-if="!versions" class="ms-2" :provider="detail.provider" :manga-id="detail.manga_id" />
    <span v-if="versions" class="text-secondary ms-2">as</span>
    <span v-if="versions" class="badge" :class="detail.format === 'PDF' ? 'text-bg-warning' : 'text-bg-secondary'" data-test="fetch-format">{{ detail.format }}</span>
    <template v-if="versions && detail.processing">
      <span class="text-secondary ms-2">then</span>
      <span v-if="detail.processing_profile" class="fw-semibold">{{ detail.processing_profile }}</span>
      <span v-for="b in stepBadges(detail.processing)" :key="b" class="badge text-bg-info" data-test="fetch-step">{{ b }}</span>
    </template>
  </div>
  <MemoryLine v-if="detail.memory" :memory="detail.memory" />
  <HelpText v-if="versions && (detail.no_pages || detail.format === 'PDF')" data-test="fetch-pdf-note">{{ pdfHelp }}</HelpText>
  <PlanRows>
    <PlanRow v-for="c in detail.found" :key="'f' + c.number" :title="title(c)" data-test="fetch-row">
      <template #badges>
        <span v-if="c.from_title" class="text-secondary"><i class="bi bi-arrow-left me-1" />“{{ c.from_title }}”</span>
        <span class="badge" :class="versions ? 'text-bg-info' : 'text-bg-success'">{{ versions ? 'as a version' : 'download' }}</span>
      </template>
    </PlanRow>
    <PlanRow v-for="c in detail.not_found" :key="'n' + c.number" :title="title(c)">
      <template #badges><span class="badge text-bg-warning">not on <ProviderName v-if="from()" :id="from()" /><template v-else>the other provider</template></span></template>
    </PlanRow>
    <PlanRow v-for="c in detail.downloaded" :key="'d' + c.number" :title="title(c)">
      <template #badges><span class="badge text-bg-light border">here already</span></template>
    </PlanRow>
  </PlanRows>
</template>
