<script setup lang="ts">
import ProviderName from '@/components/ProviderName.vue'
import FileChip from '@/components/FileChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { chapterNumber, type FillPlan } from './types'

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
  </div>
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
