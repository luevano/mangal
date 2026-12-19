<script setup lang="ts">
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { Binding } from './types'

// approving automatic bindings (kind approve): each provider manga's, its score stays
defineProps<{ detail: Binding[] }>()
</script>

<template>
  <PlanRows>
    <PlanRow v-for="b in detail" :key="`${b.provider}/${b.manga_id}`">
      <template #title
        ><ProviderName :id="b.provider!" icon />
        <span class="text-secondary">{{ b.manga_id }}</span></template
      >
      <template #badges>
        <MetaIDBadge :source="b.source" :id="b.id" :origin="b.origin" :score="b.score" />
        <i class="bi bi-arrow-right text-secondary" />
        <MetaIDBadge :source="b.source" :id="b.id" :origin="b.origin" :score="b.score" approved />
      </template>
    </PlanRow>
  </PlanRows>
</template>
