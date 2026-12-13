<script setup lang="ts">
import { chaptersLabel } from '@/composables/format'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { UpgradePlan } from './types'

// upgrading the library's files (kind upgrade): what changes, then per manga its kinds as
// badges and their chapter ranges, the chapters without a provider manga
defineProps<{ detail: UpgradePlan }>()
</script>

<template>
  <PlanCounts :parts="[`${detail.mangas.length} ${detail.mangas.length === 1 ? 'manga' : 'mangas'}`, detail.up_to_date && `${detail.up_to_date} up to date`]" />
  <div class="d-flex flex-wrap gap-1 mb-2 small" data-test="upgrade-plan-kinds">
    <span v-for="k in detail.kinds" :key="k.kind" class="badge text-bg-info" :title="`${k.chapters} chapters in ${k.mangas} mangas`">{{ k.what }}: {{ k.chapters }}</span>
  </div>
  <PlanRows>
    <PlanRow v-for="m in detail.mangas" :key="m.id" :manga="m.id" :title="m.title" expandable data-test="upgrade-plan-row">
      <template #badges>
        <span v-for="k in m.kinds" :key="k.kind" class="badge text-bg-secondary">{{ k.kind }} {{ k.chapters }}</span>
        <span v-if="m.unfillable?.length" class="badge text-bg-warning">{{ m.unfillable.length }} without a source</span>
      </template>
      <PlanFact v-for="k in m.kinds" :key="k.kind" :label="k.what">{{ chaptersLabel(k.ranges) }}</PlanFact>
      <PlanFact v-if="m.unfillable_ranges" label="No source"><span class="text-warning">{{ chaptersLabel(m.unfillable_ranges) }}</span></PlanFact>
    </PlanRow>
  </PlanRows>
</template>
