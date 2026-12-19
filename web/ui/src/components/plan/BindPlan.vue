<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import BeforeAfter from './BeforeAfter.vue'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import type { BindDetail } from './types'

const { t } = useI18n()

// binding a provider's manga to a metadata id, or unbinding it (kinds bind, unbind)
defineProps<{ detail: BindDetail }>()
</script>

<template>
  <div class="small" data-test="bind-plan">
    <PlanFact :label="t('plan.fact.manga')"
      ><ProviderName :id="detail.provider" icon />
      <span class="text-secondary">{{ detail.manga_id }}</span></PlanFact
    >
    <PlanFact :label="t('plan.bind.binding')">
      <MetaIDBadge
        v-if="detail.previous && detail.previous !== detail.id"
        :source="detail.source"
        :id="detail.previous"
        class="opacity-50 text-decoration-line-through"
      />
      <i
        v-if="detail.previous && detail.previous !== detail.id"
        class="bi bi-arrow-right text-secondary"
      />
      <MetaIDBadge v-if="detail.id" :source="detail.source" :id="detail.id" />
      <span v-else class="badge text-bg-danger">{{ t('plan.bind.unbound') }}</span>
      <span v-if="detail.title">“{{ detail.title }}”</span>
      <span v-if="detail.previous === detail.id" class="text-secondary">{{
        t('plan.bind.bound_already')
      }}</span>
    </PlanFact>
    <PlanFact v-if="detail.primary" :label="t('plan.fact.primary')">
      <BeforeAfter :from="detail.was_primary || t('plan.none')" :to="detail.source" />
      <span class="text-secondary">{{ t('plan.bind.primary_follows') }}</span>
    </PlanFact>
    <PlanFact v-if="detail.marker" :label="t('plan.fact.marker')"
      ><FileChip :path="detail.marker" />
      <span class="text-secondary">{{ t('plan.bind.marker_gets_ids') }}</span></PlanFact
    >
  </div>
</template>
