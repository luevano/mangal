<script setup lang="ts">
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { Manga } from './types'

// forgetting library mangas (kind forget): the library's records go, the files stay
defineProps<{ detail: Manga[] }>()
</script>

<template>
  <PlanCounts :parts="[`${detail.length} ${detail.length === 1 ? 'manga' : 'mangas'} forgotten`, 'the files stay']" />
  <PlanRows>
    <PlanRow v-for="m in detail" :key="m.ID" :manga="m.ID" :slug="m.Slug ?? ''" :title="m.Title">
      <template #badges><span class="badge text-bg-light border">{{ m.Chapters }} chapters</span><span class="badge text-bg-warning">forgotten</span></template>
    </PlanRow>
  </PlanRows>
</template>
