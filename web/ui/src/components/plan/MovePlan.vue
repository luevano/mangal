<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed } from 'vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import SourceOutcome from './SourceOutcome.vue'
import { rel, type MovePlan } from './types'

const { t } = useI18n()

// changing a library manga's source (kind move): the source it gets, the sources it keeps,
// its title and folder before → after as the settings give them and why, the marker, its
// watch and bindings
const props = defineProps<{ detail: MovePlan }>()
const d = computed(() => props.detail)
const kept = computed(() =>
  (d.value.Manga.Sources ?? []).filter(
    (s) => s.Provider !== d.value.Provider.id || s.MangaID !== d.value.To.id
  )
)
</script>

<template>
  <PlanRows>
    <PlanRow :manga="d.Manga.ID" :slug="d.Manga.Slug ?? ''" :title="d.Manga.Title">
      <template #badges>
        <span v-if="d.SourceOnly" class="badge text-bg-light border">{{
          t('plan.move.provider_only')
        }}</span>
      </template>
      <PlanFact :label="t('common.provider')">
        <span class="badge text-bg-success">{{
          d.HasSource ? t('plan.move.has') : t('plan.move.adds')
        }}</span>
        <ProviderName :id="d.Provider.id" icon /> <span>“{{ d.To.title }}”</span>
      </PlanFact>
      <PlanFact v-if="kept.length" :label="t('plan.move.keeps')">
        <span v-for="s in kept" :key="s.Provider + s.MangaID" class="badge text-bg-light border"
          ><ProviderName :id="s.Provider"
        /></span>
      </PlanFact>
      <PlanFact :label="t('plan.move.title')"
        ><BeforeAfter :from="d.Manga.Title" :to="d.Title"
      /></PlanFact>
      <PlanFact :label="t('plan.fact.folder')">
        <BeforeAfter v-if="d.Marker" files :from="rel(d.From, d.Root)" :to="rel(d.Dir, d.Root)" />
        <span v-else class="text-secondary">{{ t('plan.move.no_folder') }}</span>
        <span v-if="d.ProviderDirName" class="text-secondary">{{
          t('plan.move.old_provider_folder', { name: d.ProviderDirName })
        }}</span>
      </PlanFact>
      <SourceOutcome v-if="d.Outcome" :outcome="d.Outcome" :manga="d.Manga.ID" />
      <PlanFact v-if="d.Marker" label=".libmangal.json">
        <BeforeAfter
          :from="d.Old ? `${d.Old.provider} ${d.Old.manga.id}` : undefined"
          :to="`${d.Marker.provider} ${d.Marker.manga.id}`"
        />
      </PlanFact>
      <PlanFact v-if="d.Watch || d.Watched" :label="t('plan.fact.watch')">
        <span v-if="d.Watch" class="badge text-bg-info">{{ t('plan.move.watch_relinked') }}</span>
        <span v-else class="badge text-bg-light border">{{ t('plan.move.follows_already') }}</span>
      </PlanFact>
      <PlanFact v-if="d.Bindings?.length" :label="t('plan.move.bindings_copied')">
        <MetaIDBadge v-for="b in d.Bindings" :key="b.source" :source="b.source" :id="b.id" />
      </PlanFact>
    </PlanRow>
  </PlanRows>
</template>
