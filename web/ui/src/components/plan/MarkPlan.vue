<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import PlanSource from './PlanSource.vue'
import type { MarkDetail } from './types'

const { t } = useI18n()

// writing the folders' markers (kind mark): each folder's .libmangal.json, its provider
// manga and ids
defineProps<{ detail: MarkDetail }>()
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.mark.written', { n: detail.Marked?.length ?? 0 }, detail.Marked?.length ?? 0),
      detail.Unchanged?.length && t('plan.mark.up_to_date', { n: detail.Unchanged.length })
    ]"
  />
  <PlanRows>
    <PlanRow
      v-for="m in detail.Marked ?? []"
      :key="m.Manga.ID"
      :manga="m.Manga.ID"
      :slug="m.Manga.Slug ?? ''"
      :title="m.Manga.Title"
    >
      <template #badges>
        <PlanSource :id="m.Info.manga.id" :provider="m.Info.provider" :title="m.Info.manga.title" />
        <MetaIDBadge
          v-for="id in m.Info.metadata_ids ?? []"
          :key="id.code"
          :source="id.code"
          :id="id.raw"
        />
        <span class="badge text-bg-secondary">.libmangal.json</span>
      </template>
    </PlanRow>
  </PlanRows>
</template>
