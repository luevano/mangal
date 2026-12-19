<script setup lang="ts">
import { computed } from 'vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import SourceOutcome from './SourceOutcome.vue'
import { rel, type MovePlan } from './types'

// changing a library manga's source (kind move): the source it gets, the sources it keeps,
// its title and folder before → after as the settings give them and why, the marker, its
// watch and bindings
const props = defineProps<{ detail: MovePlan }>()
const d = computed(() => props.detail)
const kept = computed(() => (d.value.Manga.Sources ?? []).filter((s) => s.Provider !== d.value.Provider.id || s.MangaID !== d.value.To.id))
</script>

<template>
  <PlanRows>
    <PlanRow :manga="d.Manga.ID" :slug="d.Manga.Slug ?? ''" :title="d.Manga.Title">
      <template #badges>
        <span v-if="d.SourceOnly" class="badge text-bg-light border">provider only</span>
      </template>
      <PlanFact label="Provider">
        <span class="badge text-bg-success">{{ d.HasSource ? 'has' : 'adds' }}</span>
        <ProviderName :id="d.Provider.id" icon /> <span>“{{ d.To.title }}”</span>
      </PlanFact>
      <PlanFact v-if="kept.length" label="Keeps">
        <span v-for="s in kept" :key="s.Provider + s.MangaID" class="badge text-bg-light border"><ProviderName :id="s.Provider" /></span>
      </PlanFact>
      <PlanFact label="Title"><BeforeAfter :from="d.Manga.Title" :to="d.Title" /></PlanFact>
      <PlanFact label="Folder">
        <BeforeAfter v-if="d.Marker" files :from="rel(d.From, d.Root)" :to="rel(d.Dir, d.Root)" />
        <span v-else class="text-secondary">none of its own</span>
        <span v-if="d.ProviderDirName" class="text-secondary">in the provider's old folder (a rename makes it {{ d.ProviderDirName }})</span>
      </PlanFact>
      <SourceOutcome v-if="d.Outcome" :outcome="d.Outcome" :manga="d.Manga.ID" />
      <PlanFact v-if="d.Marker" label=".libmangal.json">
        <BeforeAfter :from="d.Old ? `${d.Old.provider} ${d.Old.manga.id}` : undefined" :to="`${d.Marker.provider} ${d.Marker.manga.id}`" />
      </PlanFact>
      <PlanFact v-if="d.Watch || d.Watched" label="Watch">
        <span v-if="d.Watch" class="badge text-bg-info">re-linked to the new manga</span>
        <span v-else class="badge text-bg-light border">follows it already</span>
      </PlanFact>
      <PlanFact v-if="d.Bindings?.length" label="Bindings copied">
        <MetaIDBadge v-for="b in d.Bindings" :key="b.source" :source="b.source" :id="b.id" />
      </PlanFact>
    </PlanRow>
  </PlanRows>
</template>
