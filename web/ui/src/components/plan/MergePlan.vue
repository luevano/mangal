<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, folderOf, type MergePlan } from './types'

const { t } = useI18n()

// merging a library manga into another (kind merge): the one kept, the one merged, the
// chapter files moved in and those trashed (the kept one has them)
const props = defineProps<{ detail: MergePlan }>()
const files = computed(() =>
  [
    ...(props.detail.Moves ?? []).map((m) => ({ path: m.To, gone: false })),
    ...(props.detail.Trashed ?? []).map((path) => ({ path, gone: true }))
  ].sort((a, b) => base(a.path).localeCompare(base(b.path), undefined, { numeric: true }))
)
</script>

<template>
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
      <span v-if="detail.Other.Dir" class="text-secondary ms-2">{{
        t('plan.merge.left_to_trash')
      }}</span>
    </PlanRow>
  </PlanRows>
  <PlanCounts
    :parts="[
      t('plan.merge.moved_in', { n: detail.Moves?.length ?? 0 }),
      detail.Trashed?.length && t('plan.merge.to_trash_has', { n: detail.Trashed.length })
    ]"
  />
  <table v-if="files.length" class="table table-sm small align-middle mb-0">
    <tbody>
      <tr v-for="f in files" :key="f.path" data-test="merge-file">
        <td><FileChip :path="base(f.path)" :gone="f.gone" /></td>
        <td class="col-fit text-end">
          <span class="badge" :class="f.gone ? 'text-bg-warning' : 'text-bg-success'">{{
            f.gone ? t('plan.merge.file_trashed') : t('plan.merge.file_moved')
          }}</span>
        </td>
      </tr>
    </tbody>
  </table>
</template>
