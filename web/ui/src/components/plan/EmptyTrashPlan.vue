<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { size as bytes } from '@/composables/format'
import TimeText from '@/components/TimeText.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import CodeText from '@/components/CodeText.vue'
import TrashFolders from '@/components/TrashFolders.vue'
import { batchAt, batchKind } from '@/composables/trash'
import type { EmptyTrashPlan, TrashBatch } from './types'

const { t } = useI18n()

// emptying the trash (kind empty-trash): each batch by what trashed it, opening to its folders;
// operations that
// can't be undone any more after it
const props = defineProps<{ detail: EmptyTrashPlan }>()
const blocked = (id?: number) => !!props.detail.Blocked?.some((o) => o.ID === id)
// those no batch stands for
const others = computed(() =>
  (props.detail.Blocked ?? []).filter((o) => !props.detail.Batches?.some((b) => b.Op?.ID === o.ID))
)
const folders = (b: TrashBatch) =>
  (b.Folders ?? []).map((f) => ({
    path: f.Path,
    chapters: f.Chapters,
    files: f.Files,
    size: f.Size
  }))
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
    <PlanRow
      v-for="b in detail.Batches ?? []"
      :key="b.Name"
      :expandable="!!b.Folders?.length"
      data-test="empty-batch"
    >
      <template #title
        ><CodeText
          v-if="b.Op"
          :code="b.Op.SummaryCode"
          :args="b.Op.SummaryArgs ?? undefined"
          :english="b.Op.Summary"
        /><template v-else>{{
          b.Folders?.[0]?.Path || batchKind(b.Name) || b.Name
        }}</template></template
      >
      <template #badges
        ><TimeText v-if="batchAt(b.Name)" :at="batchAt(b.Name)" /><span
          v-if="blocked(b.Op?.ID)"
          class="badge text-bg-warning"
          >{{ t('plan.empty_trash.no_undo_after') }}</span
        ><span class="badge text-bg-light border">{{
          t('plan.empty_trash.files', { n: b.Files }, b.Files)
        }}</span
        ><span class="badge text-bg-danger">{{ bytes(b.Size) }}</span></template
      >
      <TrashFolders :folders="folders(b)" />
    </PlanRow>
    <PlanRow v-for="o in others" :key="'o' + o.ID" :title="o.Summary">
      <template #badges
        ><TimeText :at="o.Started" /><span class="badge text-bg-warning">{{
          t('plan.empty_trash.no_undo_after')
        }}</span></template
      >
    </PlanRow>
  </PlanRows>
</template>
