<script setup lang="ts">
import { size as bytes } from '@/composables/format'
import TimeText from '@/components/TimeText.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { EmptyTrashPlan } from './types'

// emptying the trash (kind empty-trash): each batch, its files and size; operations that
// can't be undone any more after it
defineProps<{ detail: EmptyTrashPlan }>()
</script>

<template>
  <PlanCounts :parts="[`${detail.Files} files`, bytes(detail.Size), detail.Blocked?.length && `${detail.Blocked.length} operations lose their undo`]" />
  <PlanRows>
    <PlanRow v-for="b in detail.Batches ?? []" :key="b.Name" :title="b.Name">
      <template #badges><span class="badge text-bg-light border">{{ b.Files }} files</span><span class="badge text-bg-danger">{{ bytes(b.Size) }}</span></template>
    </PlanRow>
    <PlanRow v-for="o in detail.Blocked ?? []" :key="'o' + o.ID" :title="o.Summary">
      <template #badges><TimeText :at="o.Started" /><span class="badge text-bg-warning">no undo after this</span></template>
    </PlanRow>
  </PlanRows>
</template>
