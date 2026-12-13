<script setup lang="ts">
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ProviderName from '@/components/ProviderName.vue'
import BeforeAfter from './BeforeAfter.vue'
import FileChip from '@/components/FileChip.vue'
import PlanFact from './PlanFact.vue'
import type { BindDetail } from './types'

// binding a provider's manga to a metadata id, or unbinding it (kinds bind, unbind)
defineProps<{ detail: BindDetail }>()
</script>

<template>
  <div class="small" data-test="bind-plan">
    <PlanFact label="Manga"><ProviderName :id="detail.provider" icon /> <span class="text-secondary">{{ detail.manga_id }}</span></PlanFact>
    <PlanFact label="Binding">
      <MetaIDBadge v-if="detail.previous && detail.previous !== detail.id" :source="detail.source" :id="detail.previous" class="opacity-50 text-decoration-line-through" />
      <i v-if="detail.previous && detail.previous !== detail.id" class="bi bi-arrow-right text-secondary" />
      <MetaIDBadge v-if="detail.id" :source="detail.source" :id="detail.id" />
      <span v-else class="badge text-bg-danger">unbound</span>
      <span v-if="detail.title">“{{ detail.title }}”</span>
      <span v-if="detail.previous === detail.id" class="text-secondary">(bound already)</span>
    </PlanFact>
    <PlanFact v-if="detail.primary" label="Primary">
      <BeforeAfter :from="detail.was_primary || 'none'" :to="detail.source" />
      <span class="text-secondary">the next downloads' metadata follow it</span>
    </PlanFact>
    <PlanFact v-if="detail.marker" label="Marker"><FileChip :path="detail.marker" /> <span class="text-secondary">gets the ids</span></PlanFact>
  </div>
</template>
