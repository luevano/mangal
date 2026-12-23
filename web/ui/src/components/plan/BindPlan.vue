<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import type { BindDetail } from './types'
import ChangeRow from './ChangeRow.vue'
import ChangeTable from './ChangeTable.vue'
import PlanFacts from './PlanFacts.vue'
import PlanSource from './PlanSource.vue'
import SiteText from '@/components/SiteText.vue'
import { sourceNames } from '@/composables/format'

const { t } = useI18n()

// binding a provider's manga to a metadata id, or unbinding it (kinds bind, unbind)
defineProps<{ detail: BindDetail }>()
</script>

<template>
  <div data-test="bind-plan">
    <PlanFacts>
      <PlanFact :label="t('plan.fact.manga')"
        ><PlanSource :id="detail.manga_id" :provider="detail.provider" />
        <span v-if="detail.title">“{{ detail.title }}”</span></PlanFact
      >
    </PlanFacts>
    <ChangeTable>
      <ChangeRow
        :label="sourceNames[detail.source] ?? detail.source"
        :same="detail.previous === detail.id"
      >
        <template #now
          ><MetaIDBadge v-if="detail.previous" :source="detail.source" :id="detail.previous" /><span
            v-else
            class="text-secondary"
            >{{ t('plan.none') }}</span
          ></template
        >
        <template #after
          ><MetaIDBadge v-if="detail.id" :source="detail.source" :id="detail.id" /><span
            v-else
            class="badge text-bg-danger"
            >{{ t('plan.bind.unbound') }}</span
          ></template
        >
      </ChangeRow>
      <ChangeRow v-if="detail.primary" :label="t('plan.fact.primary')">
        <template #now
          ><SiteText
            :text="
              detail.was_primary
                ? (sourceNames[detail.was_primary] ?? detail.was_primary)
                : t('plan.none')
            "
        /></template>
        <template #after
          ><SiteText :text="sourceNames[detail.source] ?? detail.source" />
          <span class="text-secondary">{{ t('plan.bind.primary_follows') }}</span></template
        >
      </ChangeRow>
    </ChangeTable>
    <PlanFacts v-if="detail.marker">
      <PlanFact :label="t('plan.fact.marker')"
        ><FileChip :path="detail.marker" />
        <span class="text-secondary">{{ t('plan.bind.marker_gets_ids') }}</span></PlanFact
      >
    </PlanFacts>
  </div>
</template>
