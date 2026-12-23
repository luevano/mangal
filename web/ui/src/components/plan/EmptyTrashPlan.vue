<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { size as bytes } from '@/composables/format'
import TimeText from '@/components/TimeText.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import type { EmptyTrashPlan } from './types'

const { t } = useI18n()

// emptying the trash (kind empty-trash): each batch, its files and size; operations that
// can't be undone any more after it
defineProps<{ detail: EmptyTrashPlan }>()
</script>

<template>
  <PlanCounts
    :parts="[
      t('plan.empty_trash.files', { n: detail.Files }, detail.Files),
      bytes(detail.Size),
      detail.Blocked?.length && t('plan.empty_trash.lose_undo', { n: detail.Blocked.length })
    ]"
  />
  <PlanRows>
    <PlanRow v-for="b in detail.Batches ?? []" :key="b.Name" :title="b.Name">
      <template #badges
        ><span class="badge text-bg-light border">{{
          t('plan.empty_trash.files', { n: b.Files }, b.Files)
        }}</span
        ><span class="badge text-bg-danger">{{ bytes(b.Size) }}</span></template
      >
    </PlanRow>
    <PlanRow v-for="o in detail.Blocked ?? []" :key="'o' + o.ID" :title="o.Summary">
      <template #badges
        ><TimeText :at="o.Started" /><span class="badge text-bg-warning">{{
          t('plan.empty_trash.no_undo_after')
        }}</span></template
      >
    </PlanRow>
  </PlanRows>
</template>
