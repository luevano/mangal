<script setup lang="ts">
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { MarkDetail } from './types'

// writing the folders' markers (kind mark): each folder's .libmangal.json, its provider
// manga and ids
defineProps<{ detail: MarkDetail }>()
</script>

<template>
  <PlanCounts :parts="[`${detail.Marked?.length ?? 0} markers written`, detail.Unchanged?.length && `${detail.Unchanged.length} up to date`]" />
  <PlanRows>
    <PlanRow v-for="m in detail.Marked ?? []" :key="m.Manga.ID" :manga="m.Manga.ID" :slug="m.Manga.Slug ?? ''" :title="m.Manga.Title">
      <template #badges>
        <ProviderName :id="m.Info.provider" />
        <MetaIDBadge v-for="id in m.Info.metadata_ids ?? []" :key="id.code" :source="id.code" :id="id.raw" />
        <span class="badge text-bg-secondary">.libmangal.json</span>
      </template>
    </PlanRow>
  </PlanRows>
</template>
