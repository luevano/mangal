<script setup lang="ts">
import ProviderName from '@/components/ProviderName.vue'
import { chaptersLabel } from '@/composables/format'
import PlanFact from './PlanFact.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { OriginDetail } from './types'

// setting the site manga of chapters (kind origin): the manga, the chapters that get it,
// those that have it, the manga ids they had
defineProps<{ detail: OriginDetail }>()
</script>

<template>
  <PlanRows>
    <PlanRow :title="detail.title || detail.manga_id" data-test="origin-row">
      <template #title>
        <ProviderName :id="detail.provider" icon /> {{ detail.title || 'manga' }} <span class="text-secondary">{{ detail.manga_id }}</span>
      </template>
      <PlanFact v-if="detail.ranges" label="Gets it"><span class="badge text-bg-info">{{ chaptersLabel(detail.ranges) }}</span></PlanFact>
      <PlanFact v-if="detail.already" label="Has it"><span class="badge text-bg-light border">{{ chaptersLabel(detail.already) }}</span></PlanFact>
      <PlanFact v-for="(r, id) in detail.was ?? {}" :key="id" label="Had">
        <span class="badge text-bg-light border">{{ chaptersLabel(r) }}</span> <span class="text-secondary">manga</span> {{ id }}
      </PlanFact>
    </PlanRow>
  </PlanRows>
</template>
