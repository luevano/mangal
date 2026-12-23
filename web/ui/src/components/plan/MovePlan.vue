<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import FileChip from '@/components/FileChip.vue'
import MarkedChange from '@/components/MarkedChange.vue'
import ChangeRow from './ChangeRow.vue'
import ChangeTable from './ChangeTable.vue'
import PlanFact from './PlanFact.vue'
import PlanFacts from './PlanFacts.vue'
import PlanSource from './PlanSource.vue'
import SourceOutcome from './SourceOutcome.vue'
import { rel, type MovePlan } from './types'

const { t } = useI18n()

// changing a library manga's source (kind move): the source it gets, the sources it keeps,
// its title, folder and marker now and after as the settings give them, and why, its watch and
// bindings
const props = defineProps<{ detail: MovePlan }>()
const d = computed(() => props.detail)
const kept = computed(() =>
  (d.value.Manga.Sources ?? []).filter(
    (s) => s.Provider !== d.value.Provider.id || s.MangaID !== d.value.To.id
  )
)
const now = computed(() => {
  const list = d.value.Manga.Sources ?? []
  return list.find((s) => s.Current) ?? list[0]
})
// it keeps every id: the ones copied to the new provider's manga, and its own (a binding of
// the same site comes first)
const bindings = computed(() => {
  const list = (d.value.Bindings ?? []).map((b) => ({ source: b.source, id: b.id }))
  for (const m of d.value.Manga.MetadataIDs ?? [])
    if (!list.some((b) => b.source === m.code)) list.push({ source: m.code, id: m.raw })
  return list
})
const from = computed(() => rel(d.value.From, d.value.Root))
const to = computed(() => rel(d.value.Dir, d.value.Root))
</script>

<template>
  <ChangeTable>
    <ChangeRow :label="t('common.provider')">
      <template #now
        ><PlanSource
          v-if="now"
          :id="now.MangaID"
          :provider="now.Provider"
          :title="now.Title"
        /><span v-else class="text-secondary">{{ t('plan.none') }}</span></template
      >
      <template #after>
        <PlanSource :id="d.To.id" :provider="d.Provider.id" :title="d.To.title" />
        <span v-if="d.To.title !== d.Manga.Title" class="ms-1">“{{ d.To.title }}”</span>
        <span v-if="d.HasSource" class="badge text-bg-light border ms-1">{{
          t('plan.move.has')
        }}</span>
        <span v-if="d.SourceOnly" class="badge text-bg-light border ms-1">{{
          t('plan.move.provider_only')
        }}</span>
      </template>
    </ChangeRow>
    <ChangeRow :label="t('plan.move.title')" :same="d.Manga.Title === d.Title">
      <template #now>{{ d.Manga.Title }}</template>
      <template #after><MarkedChange :from="d.Manga.Title" :to="d.Title" /></template>
    </ChangeRow>
    <ChangeRow :label="t('plan.fact.folder')" :same="!!d.Marker && from === to">
      <template #now
        ><FileChip v-if="d.From" :path="from" :gone="!!d.Marker && from !== to"
      /></template>
      <template #after>
        <FileChip v-if="d.Marker" :path="to"><MarkedChange :from="from" :to="to" /></FileChip>
        <span v-else class="text-secondary">{{ t('plan.move.no_folder') }}</span>
        <div v-if="d.ProviderDirName" class="text-secondary">
          {{ t('plan.move.old_provider_folder', { name: d.ProviderDirName }) }}
        </div>
      </template>
    </ChangeRow>
    <ChangeRow v-if="d.Marker" label=".libmangal.json">
      <template #now
        ><PlanSource
          v-if="d.Old"
          :id="d.Old.manga.id"
          :provider="d.Old.provider"
          :title="d.Old.manga.title"
        /><span v-else class="text-secondary">{{ t('plan.none') }}</span></template
      >
      <template #after
        ><PlanSource
          :id="d.Marker.manga.id"
          :provider="d.Marker.provider"
          :title="d.Marker.manga.title"
      /></template>
    </ChangeRow>
  </ChangeTable>
  <PlanFacts>
    <SourceOutcome v-if="d.Outcome" :outcome="d.Outcome" :manga="d.Manga.ID" />
    <PlanFact v-if="kept.length" :label="t('plan.move.keeps')">
      <PlanSource
        v-for="s in kept"
        :id="s.MangaID"
        :key="s.Provider + s.MangaID"
        :provider="s.Provider"
        :title="s.Title"
      />
    </PlanFact>
    <PlanFact v-if="d.Watch || d.Watched" :label="t('plan.fact.watch')">
      <span v-if="d.Watch" class="badge text-bg-info">{{ t('plan.move.watch_relinked') }}</span>
      <span v-else class="badge text-bg-light border">{{ t('plan.move.follows_already') }}</span>
    </PlanFact>
    <PlanFact v-if="bindings.length" :label="t('plan.move.bindings_kept')">
      <MetaIDBadge v-for="b in bindings" :key="b.source" :source="b.source" :id="b.id" />
    </PlanFact>
  </PlanFacts>
</template>
