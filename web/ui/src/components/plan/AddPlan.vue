<script setup lang="ts">
import MangaChip from '@/components/MangaChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import DownloadProcessingBadge from '@/components/DownloadProcessingBadge.vue'
import { processingSteps } from '@/composables/versions'
import { usePlan } from '@/stores/plan'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import SourceOutcome from './SourceOutcome.vue'
import type { AddDetail } from './types'

// adding a provider's manga to the library (kind add): where it goes, its bindings, watch, processing
defineProps<{ detail: AddDetail }>()
const p = usePlan()
</script>

<template>
  <div class="small" data-test="add-plan">
    <PlanFact label="Manga">
      <span class="fw-semibold">{{ detail.Title }}</span>
      <span class="text-secondary">from</span> <ProviderName :id="detail.Provider" icon />
    </PlanFact>
    <PlanFact v-if="detail.SourceOf" label="Added as">
      <span class="badge text-bg-info">another provider</span> of
      <MangaChip :id="detail.SourceOf.ID" :title="detail.SourceOf.Title" @navigate="p.close()" />
      <span class="text-secondary">· its downloads go to</span> <FileChip :path="detail.Folder" />
    </PlanFact>
    <PlanFact v-else label="Folder">
      <FileChip :path="detail.Folder" />
      <span v-if="detail.Exists" class="badge text-bg-warning">there already</span>
      <span v-else class="text-secondary">made by its first download</span>
    </PlanFact>
    <SourceOutcome v-if="detail.Outcome" :outcome="detail.Outcome" />
    <PlanFact v-if="detail.Other && !detail.SourceOf" label="Also in library">
      <MangaChip :id="detail.Other.ID" :title="detail.Other.Title" @navigate="p.close()" />
      <template v-if="detail.Other.Provider"><span class="text-secondary">from</span> <ProviderName :id="detail.Other.Provider" /></template>
      <FileChip :path="detail.Other.Folder" />
    </PlanFact>
    <PlanFact label="Bindings">
      <MetaIDBadge v-for="b in detail.Bindings ?? []" :key="b.source" :source="b.source" :id="b.id" :star="b.default" :origin="b.origin" :score="b.score" :approved="b.approved" />
      <span v-if="!detail.Bindings?.length" class="text-secondary">none: the folder is named from the provider's title</span>
    </PlanFact>
    <PlanFact label="Watch">
      <span v-if="detail.Watched" class="badge text-bg-light border">watched already</span>
      <span v-else-if="detail.Watch" class="badge" :class="detail.Watch === 'paused' ? 'text-bg-warning' : 'text-bg-success'">{{ detail.Watch === 'paused' ? 'watch, paused' : 'watch' }}</span>
      <span v-else class="text-secondary">no watch</span>
    </PlanFact>
    <PlanFact label="Processing">
      <span v-if="detail.Processing">{{ processingSteps(detail.Processing) }}</span>
      <span v-else class="text-secondary">the server's default</span>
    </PlanFact>
    <PlanFact v-if="detail.Download" label="Then download">
      <span class="badge text-bg-info">{{ detail.Download }}</span>
      <DownloadProcessingBadge :library="detail.SourceOf?.ID" :provider="detail.Provider" :manga-id="detail.MangaID" :processing="detail.Processing ?? undefined" />
    </PlanFact>
  </div>
</template>
