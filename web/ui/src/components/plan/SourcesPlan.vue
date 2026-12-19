<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import SourceOutcome from './SourceOutcome.vue'
import BeforeAfter from './BeforeAfter.vue'
import type { SourcesDetail } from './types'

// linking library mangas to MangaDex by AniList id (kind sources): per manga what was
// found (linked, a pick, none, under another provider's folder, failed)
defineProps<{ detail: SourcesDetail }>()
</script>

<template>
  <PlanCounts
    :parts="[`${detail.linked} linked`, detail.picks && `${detail.picks} to pick`, detail.none && `${detail.none} not on MangaDex`, detail.elsewhere && `${detail.elsewhere} in another provider's folder`, detail.failed && `${detail.failed} failed`]"
  />
  <PlanRows>
    <PlanRow v-for="r in detail.results ?? []" :key="r.manga" :manga="r.manga" :title="r.title" data-test="sources-row">
      <template #badges>
        <MetaIDBadge source="al" :id="r.anilist" />
        <span v-if="r.error" class="badge text-bg-danger">failed</span>
        <span v-else-if="r.provider" class="badge text-bg-success">linked</span>
        <span v-else-if="r.elsewhere" class="badge text-bg-warning">another provider's folder</span>
        <span v-else-if="r.candidates?.length" class="badge text-bg-warning">{{ r.dismissed ? 'pick dismissed' : 'to pick' }}</span>
        <span v-else class="badge text-bg-light border">not on MangaDex</span>
      </template>
      <PlanFact v-if="r.provider && r.to" label="Linked to"><ProviderName :id="r.provider" icon /> {{ r.to.title }} <span class="text-secondary">{{ r.to.id }}</span></PlanFact>
      <PlanFact v-if="r.outcome" label="Title"><BeforeAfter :from="r.title" :to="r.outcome.title" /></PlanFact>
      <PlanFact v-if="r.folder" label="Folder"><FileChip :path="r.folder" /></PlanFact>
      <SourceOutcome v-if="r.outcome" :outcome="r.outcome" :manga="r.manga" />
      <PlanFact v-if="r.watch" label="Watch"><span class="badge text-bg-info">re-linked</span></PlanFact>
      <PlanFact v-if="r.elsewhere" label="Folder under"><ProviderName :id="r.elsewhere" /> <span class="text-secondary">not linked by itself: link it on its own to move its folder</span></PlanFact>
      <PlanFact v-for="c in r.candidates ?? []" :key="c.id" label="Candidate">
        {{ c.title || c.id }} <span class="text-secondary">{{ c.id }}</span>
        <span v-if="c.chapters" class="badge text-bg-light border">{{ c.chapters < 0 ? '?' : c.chapters }} chapters</span>
        <span v-if="c.hint" class="badge text-bg-light border">{{ c.hint }}</span>
      </PlanFact>
      <div v-if="r.error" class="text-danger">{{ r.error }}</div>
    </PlanRow>
  </PlanRows>
</template>
