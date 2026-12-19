<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { chaptersLabel } from '@/composables/format'
import PlanCounts from './PlanCounts.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { UpgradePlan } from './types'

const { t } = useI18n()

// upgrading the library's files (kind upgrade): what changes, then per manga its kinds as
// badges and their chapter ranges, the chapters without a provider manga
defineProps<{ detail: UpgradePlan }>()
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.mangas_n', detail.mangas.length),
      detail.up_to_date && t('plan.mark.up_to_date', { n: detail.up_to_date })
    ]"
  />
  <div class="small mb-2" data-test="upgrade-plan-kinds">
    <PlanFact v-for="k in detail.kinds" :key="k.kind" :label="k.kind">
      {{ k.what }}
      <span class="badge text-bg-info">{{
        t('plan.id_lookup.chapters_in', {
          chapters: k.chapters,
          mangas: t('plan.mangas_n', k.mangas)
        })
      }}</span>
    </PlanFact>
  </div>
  <PlanRows>
    <PlanRow
      v-for="m in detail.mangas"
      :key="m.id"
      :manga="m.id"
      :title="m.title"
      expandable
      data-test="upgrade-plan-row"
    >
      <template #badges>
        <span v-for="k in m.kinds" :key="k.kind" class="badge text-bg-secondary"
          >{{ k.kind }} {{ k.chapters }}</span
        >
        <span v-if="m.unfillable?.length" class="badge text-bg-warning">{{
          t('plan.upgrade.without_provider', { n: m.unfillable.length })
        }}</span>
      </template>
      <PlanFact v-for="k in m.kinds" :key="k.kind" :label="k.what">{{
        chaptersLabel(k.ranges)
      }}</PlanFact>
      <PlanFact v-if="m.unfillable_ranges" :label="t('plan.upgrade.no_provider')"
        ><span class="text-warning">{{ chaptersLabel(m.unfillable_ranges) }}</span></PlanFact
      >
    </PlanRow>
  </PlanRows>
</template>
