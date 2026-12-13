<script setup lang="ts">
import ProviderName from '@/components/ProviderName.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { IDLookupPlan } from './types'

// looking up the manga ids of chapters (kind id-lookup): per site its chapters and mangas,
// the sites that can't be asked and why
defineProps<{ detail: IDLookupPlan }>()
const cant = (why: string) => (why === 'not_installed' ? 'not installed' : why === 'unsupported' ? "can't tell a chapter's manga" : why)
</script>

<template>
  <PlanCounts v-if="detail.chapters" :parts="[`${detail.chapters} ${detail.chapters === 1 ? 'chapter' : 'chapters'} looked up`]" />
  <PlanRows v-if="detail.providers.length">
    <PlanRow v-for="p in detail.providers" :key="p.provider" data-test="id-lookup-row">
      <template #title><ProviderName :id="p.provider" icon /></template>
      <template #badges>
        <span class="badge text-bg-light border">{{ p.chapters }} chapters in {{ p.mangas }} {{ p.mangas === 1 ? 'manga' : 'mangas' }}</span>
        <span v-if="p.cant_look_up" class="badge text-bg-warning" :title="p.cant_look_up">skipped: {{ cant(p.cant_look_up) }}</span>
        <span v-else class="badge text-bg-info">looked up</span>
      </template>
    </PlanRow>
  </PlanRows>
</template>
