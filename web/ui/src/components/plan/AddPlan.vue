<script setup lang="ts">
import { useI18n } from 'vue-i18n'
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

const { t } = useI18n()

// adding a provider's manga to the library (kind add): where it goes, its bindings, watch, processing
defineProps<{ detail: AddDetail }>()
const p = usePlan()
</script>

<template>
  <div class="small" data-test="add-plan">
    <PlanFact :label="t('plan.fact.manga')">
      <span class="fw-semibold">{{ detail.Title }}</span>
      <span class="text-secondary">{{ t('plan.from') }}</span>
      <ProviderName :id="detail.Provider" icon />
    </PlanFact>
    <PlanFact v-if="detail.SourceOf" :label="t('plan.add.added_as')">
      <span class="badge text-bg-info">{{ t('plan.add.another_provider') }}</span>
      {{ t('plan.of') }}
      <MangaChip :id="detail.SourceOf.ID" :title="detail.SourceOf.Title" @navigate="p.close()" />
      <span class="text-secondary">{{ t('plan.add.downloads_go_to') }}</span>
      <FileChip :path="detail.Folder" />
    </PlanFact>
    <PlanFact v-else :label="t('plan.fact.folder')">
      <FileChip :path="detail.Folder" />
      <span v-if="detail.Exists" class="badge text-bg-warning">{{
        t('plan.add.there_already')
      }}</span>
      <span v-else class="text-secondary">{{ t('plan.add.made_by_first_download') }}</span>
    </PlanFact>
    <SourceOutcome v-if="detail.Outcome" :outcome="detail.Outcome" />
    <PlanFact v-if="detail.Other && !detail.SourceOf" :label="t('plan.add.also_in_library')">
      <MangaChip :id="detail.Other.ID" :title="detail.Other.Title" @navigate="p.close()" />
      <template v-if="detail.Other.Provider"
        ><span class="text-secondary">{{ t('plan.from') }}</span>
        <ProviderName :id="detail.Other.Provider"
      /></template>
      <FileChip :path="detail.Other.Folder" />
    </PlanFact>
    <PlanFact :label="t('plan.fact.bindings')">
      <MetaIDBadge
        v-for="b in detail.Bindings ?? []"
        :key="b.source"
        :source="b.source"
        :id="b.id"
        :star="b.default"
        :origin="b.origin"
        :score="b.score"
        :approved="b.approved"
      />
      <span v-if="!detail.Bindings?.length" class="text-secondary">{{
        t('plan.add.no_bindings')
      }}</span>
    </PlanFact>
    <PlanFact :label="t('plan.fact.watch')">
      <span v-if="detail.Watched" class="badge text-bg-light border">{{
        t('plan.add.watched_already')
      }}</span>
      <span
        v-else-if="detail.Watch"
        class="badge"
        :class="detail.Watch === 'paused' ? 'text-bg-warning' : 'text-bg-success'"
        >{{ detail.Watch === 'paused' ? t('plan.add.watch_paused') : t('plan.add.watch') }}</span
      >
      <span v-else class="text-secondary">{{ t('plan.add.no_watch') }}</span>
    </PlanFact>
    <PlanFact :label="t('plan.fact.processing')">
      <span v-if="detail.Processing">{{ processingSteps(detail.Processing) }}</span>
      <span v-else class="text-secondary">{{ t('plan.add.server_default') }}</span>
    </PlanFact>
    <PlanFact v-if="detail.Download" :label="t('plan.add.then_download')">
      <span class="badge text-bg-info">{{ detail.Download }}</span>
      <DownloadProcessingBadge
        :library="detail.SourceOf?.ID"
        :provider="detail.Provider"
        :manga-id="detail.MangaID"
        :processing="detail.Processing ?? undefined"
      />
    </PlanFact>
  </div>
</template>
