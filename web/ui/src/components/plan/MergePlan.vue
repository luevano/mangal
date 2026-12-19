<script setup lang="ts">
import FileChip from '@/components/FileChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, folderOf, type MergePlan } from './types'

// merging a library manga into another (kind merge): the one kept, the one merged, the
// chapter files moved in and those trashed (the kept one has them)
defineProps<{ detail: MergePlan }>()
</script>

<template>
  <PlanCounts :parts="[`${detail.Moves?.length ?? 0} chapter files moved in`, detail.Trashed?.length && `${detail.Trashed.length} to the trash (it has them)`]" />
  <PlanRows>
    <PlanRow :manga="detail.Keep.ID" :slug="detail.Keep.Slug ?? ''" :title="detail.Keep.Title">
      <template #badges><span class="badge text-bg-success">kept</span></template>
      <FileChip v-if="detail.Keep.Dir" :path="folderOf(detail.Keep)" />
    </PlanRow>
    <PlanRow :manga="detail.Other.ID" :slug="detail.Other.Slug ?? ''" :title="detail.Other.Title">
      <template #badges><span class="badge text-bg-warning">merged in, forgotten</span></template>
      <FileChip v-if="detail.Other.Dir" :path="folderOf(detail.Other)" gone /> <span v-if="detail.Other.Dir" class="text-secondary">what's left goes to the trash</span>
    </PlanRow>
    <PlanRow v-if="detail.Moves?.length" expandable :title="`${detail.Moves.length} chapter files moved`">
      <ul class="list-unstyled mb-0">
        <li v-for="m in detail.Moves" :key="m.From"><FileChip :path="base(m.To)" /></li>
      </ul>
    </PlanRow>
    <PlanRow v-if="detail.Trashed?.length" expandable :title="`${detail.Trashed.length} chapter files to the trash`">
      <ul class="list-unstyled mb-0">
        <li v-for="t in detail.Trashed" :key="t"><FileChip :path="base(t)" gone /></li>
      </ul>
    </PlanRow>
  </PlanRows>
</template>
