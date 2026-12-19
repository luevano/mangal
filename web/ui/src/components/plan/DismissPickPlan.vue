<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { DismissPickDetail } from './types'

const { t } = useI18n()

// dismissing a link pick (kind dismiss-pick): the ids it was to pick from, none linked
defineProps<{ detail: DismissPickDetail }>()
</script>

<template>
  <PlanRows>
    <PlanRow :manga="detail.manga" :title="detail.title">
      <template #badges
        ><span class="badge text-bg-light border">{{
          t('plan.dismiss_pick.nothing_bound')
        }}</span></template
      >
      <PlanFact
        v-for="c in detail.candidates"
        :key="c.id + c.from"
        :label="t('plan.dismiss_pick.dismissed')"
      >
        <MetaIDBadge v-if="detail.source !== 'md'" :source="detail.source" :id="c.id" /><template
          v-else
          >{{ c.title || c.id }}</template
        >
        <span class="text-secondary">{{ t('plan.from') }}</span> <ProviderName :id="c.from" />
      </PlanFact>
    </PlanRow>
  </PlanRows>
  <div class="small text-secondary">{{ t('plan.dismiss_pick.not_asked_again') }}</div>
</template>
