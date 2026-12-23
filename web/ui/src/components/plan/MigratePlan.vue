<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import BeforeAfter from './BeforeAfter.vue'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { MigrateDetail } from './types'

const { t } = useI18n()

type OldID = NonNullable<MigrateDetail['old_ids']>[number]

// moving data from old provider ids to the current ones (kind migrate): per id what uses
// it, the markers that change, the folders whose tag is renamed
defineProps<{ detail: MigrateDetail }>()
const counts = (id: OldID) =>
  (
    [
      [id.Sources, 'library_mangas'],
      [id.Downloads, 'downloads'],
      [id.Reads, 'reads'],
      [id.Watches, 'watches'],
      [id.Bindings, 'bindings'],
      [id.Tracking, 'trackings']
    ] as const
  ).filter(([n]) => n)
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.migrate.old_ids', { n: detail.old_ids?.length ?? 0 }, detail.old_ids?.length ?? 0),
      detail.markers?.length &&
        t('plan.migrate.markers', { n: detail.markers.length }, detail.markers.length),
      detail.tags?.length && t('plan.migrate.folder_tags', { n: detail.tags.length })
    ]"
  />
  <PlanRows>
    <PlanRow v-for="id in detail.old_ids ?? []" :key="id.Old" data-test="migrate-id">
      <template #title
        ><span class="text-secondary">{{ id.Old }}</span>
        <i class="bi bi-arrow-right text-secondary" /> {{ id.New }}
        <span class="text-secondary">{{ id.Name }}</span></template
      >
      <template #badges>
        <span v-for="[n, what] in counts(id)" :key="what" class="badge text-bg-info">{{
          t(`plan.migrate.uses.${what}`, { n })
        }}</span>
        <span
          v-if="id.Cache"
          class="badge text-bg-danger"
          :title="t('plan.migrate.cache_dropped')"
          >{{ t('plan.migrate.cache_entries', { n: id.Cache }) }}</span
        >
      </template>
      <div v-if="id.Watches" class="text-secondary">{{ t('plan.migrate.relink_after') }}</div>
    </PlanRow>
    <PlanRow
      v-if="detail.markers?.length"
      expandable
      :title="t('plan.migrate.marker_files', { n: detail.markers.length }, detail.markers.length)"
    >
      <PlanFact v-for="m in detail.markers" :key="m.Dir" :label="m.Old"
        ><FileChip :path="m.Dir" /> <i class="bi bi-arrow-right text-secondary" />
        {{ m.New }}</PlanFact
      >
    </PlanRow>
    <PlanRow
      v-if="detail.tags?.length"
      expandable
      :title="t('plan.migrate.folder_tags', { n: detail.tags.length })"
    >
      <div v-for="tag in detail.tags" :key="tag.From">
        <BeforeAfter files :from="tag.From" :to="tag.To" />
        <span v-if="tag.Skip" class="text-warning ms-1">{{
          t('plan.migrate.skipped', { why: tag.Skip })
        }}</span>
      </div>
    </PlanRow>
  </PlanRows>
</template>
