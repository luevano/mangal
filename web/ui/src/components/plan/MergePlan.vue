<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, folderOf, type MergePlan } from './types'

const { t } = useI18n()

// merging a library manga into another (kind merge): the one kept, the one merged, the
// chapter files moved in and those trashed (the kept one has them)
defineProps<{ detail: MergePlan }>()
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.merge.moved_in', { n: detail.Moves?.length ?? 0 }),
      detail.Trashed?.length && t('plan.merge.to_trash_has', { n: detail.Trashed.length })
    ]"
  />
  <PlanRows>
    <PlanRow :manga="detail.Keep.ID" :slug="detail.Keep.Slug ?? ''" :title="detail.Keep.Title">
      <template #badges
        ><span class="badge text-bg-success">{{ t('plan.merge.kept') }}</span></template
      >
      <FileChip v-if="detail.Keep.Dir" :path="folderOf(detail.Keep)" />
    </PlanRow>
    <PlanRow :manga="detail.Other.ID" :slug="detail.Other.Slug ?? ''" :title="detail.Other.Title">
      <template #badges
        ><span class="badge text-bg-warning">{{ t('plan.merge.merged_in') }}</span></template
      >
      <FileChip v-if="detail.Other.Dir" :path="folderOf(detail.Other)" gone />
      <span v-if="detail.Other.Dir" class="text-secondary">{{
        t('plan.merge.left_to_trash')
      }}</span>
    </PlanRow>
    <PlanRow
      v-if="detail.Moves?.length"
      expandable
      :title="t('plan.merge.moved', { n: detail.Moves.length })"
    >
      <ul class="list-unstyled mb-0">
        <li v-for="m in detail.Moves" :key="m.From"><FileChip :path="base(m.To)" /></li>
      </ul>
    </PlanRow>
    <PlanRow
      v-if="detail.Trashed?.length"
      expandable
      :title="t('plan.merge.files_to_trash', { n: detail.Trashed.length })"
    >
      <ul class="list-unstyled mb-0">
        <li v-for="f in detail.Trashed" :key="f"><FileChip :path="base(f)" gone /></li>
      </ul>
    </PlanRow>
  </PlanRows>
</template>
