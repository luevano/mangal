<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { MigrateDetail } from './types'

type OldID = NonNullable<MigrateDetail['old_ids']>[number]

// moving data from old provider ids to the current ones (kind migrate): per id what uses
// it, the markers that change, the folders whose tag is renamed
defineProps<{ detail: MigrateDetail }>()
const counts = (id: OldID) =>
  (
    [
      [id.Sources, 'library mangas'],
      [id.Downloads, 'downloads'],
      [id.Reads, 'reads'],
      [id.Watches, 'watches'],
      [id.Bindings, 'bindings'],
      [id.Tracking, 'trackings']
    ] as const
  ).filter(([n]) => n)
</script>

<template>
  <PlanCounts :parts="[`${detail.old_ids?.length ?? 0} old provider ids`, detail.markers?.length && `${detail.markers.length} markers`, detail.tags?.length && `${detail.tags.length} folder tags`]" />
  <PlanRows>
    <PlanRow v-for="id in detail.old_ids ?? []" :key="id.Old" data-test="migrate-id">
      <template #title><span class="text-secondary">{{ id.Old }}</span> <i class="bi bi-arrow-right text-secondary" /> {{ id.New }} <span class="text-secondary">{{ id.Name }}</span></template>
      <template #badges>
        <span v-for="[n, what] in counts(id)" :key="what" class="badge text-bg-info">{{ n }} {{ what }}</span>
        <span v-if="id.Cache" class="badge text-bg-danger" title="Dropped, filled again as needed">{{ id.Cache }} cache entries</span>
      </template>
      <div v-if="id.Watches" class="text-secondary">Check or re-link the watches after.</div>
    </PlanRow>
    <PlanRow v-if="detail.markers?.length" expandable :title="`${detail.markers.length} .libmangal.json markers`">
      <PlanFact v-for="m in detail.markers" :key="m.Dir" :label="m.Old"><FileChip :path="m.Dir" /> <i class="bi bi-arrow-right text-secondary" /> {{ m.New }}</PlanFact>
    </PlanRow>
    <PlanRow v-if="detail.tags?.length" expandable :title="`${detail.tags.length} folder tags`">
      <div v-for="t in detail.tags" :key="t.From">
        <BeforeAfter files :from="t.From" :to="t.To" />
        <span v-if="t.Skip" class="text-warning ms-1">skipped: {{ t.Skip }}</span>
      </div>
    </PlanRow>
  </PlanRows>
</template>
