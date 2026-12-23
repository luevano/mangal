<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import FileChip from '@/components/FileChip.vue'
import MangaChip from '@/components/MangaChip.vue'
import PlanCounts from './PlanCounts.vue'
import PlanRow from './PlanRow.vue'
import PlanRows from './PlanRows.vue'
import { base, folderOf, type MergePlan } from './types'

const { t } = useI18n()

// merging library mangas into another (kind merge): the one kept, each one merged, the
// chapter files moved in and those trashed (the kept one has them)
const props = defineProps<{ detail: MergePlan }>()
const merges = computed(() => [props.detail, ...(props.detail.More ?? [])])
const files = computed(() =>
  merges.value
    .flatMap((p) => [
      ...(p.Moves ?? []).map((m) => ({ path: m.To, gone: false, from: p.Other })),
      ...(p.Trashed ?? []).map((path) => ({ path, gone: true, from: p.Other }))
    ])
    .sort((a, b) => base(a.path).localeCompare(base(b.path), undefined, { numeric: true }))
)
const trashed = computed(() => files.value.filter((f) => f.gone).length)
</script>

<template>
  <PlanRows>
    <PlanRow :manga="detail.Keep.ID" :slug="detail.Keep.Slug ?? ''" :title="detail.Keep.Title">
      <template #badges
        ><span class="badge text-bg-success">{{ t('plan.merge.kept') }}</span></template
      >
      <FileChip v-if="detail.Keep.Dir" :path="folderOf(detail.Keep)" />
    </PlanRow>
    <PlanRow
      v-for="{ Other: o } in merges"
      :key="o.ID"
      :manga="o.ID"
      :slug="o.Slug ?? ''"
      :title="o.Title"
    >
      <template #badges
        ><span class="badge text-bg-warning">{{ t('plan.merge.merged_in') }}</span></template
      >
      <FileChip v-if="o.Dir" :path="folderOf(o)" gone />
      <span v-if="o.Dir" class="text-secondary ms-2">{{ t('plan.merge.left_to_trash') }}</span>
    </PlanRow>
  </PlanRows>
  <PlanCounts
    :parts="[
      t('plan.merge.moved_in', { n: files.length - trashed }, files.length - trashed),
      trashed && t('plan.merge.to_trash_has', { n: trashed })
    ]"
  />
  <table v-if="files.length" class="table table-sm small align-middle mb-0">
    <tbody>
      <tr v-for="f in files" :key="`${f.from.ID} ${f.path}`" data-test="merge-file">
        <td><FileChip :path="base(f.path)" :gone="f.gone" /></td>
        <td v-if="merges.length > 1" class="col-fit">
          <MangaChip :id="f.from.ID" :slug="f.from.Slug" />
        </td>
        <td class="col-fit text-end">
          <span class="badge" :class="f.gone ? 'text-bg-warning' : 'text-bg-success'">{{
            f.gone ? t('plan.merge.file_trashed') : t('plan.merge.file_moved')
          }}</span>
        </td>
      </tr>
    </tbody>
  </table>
</template>
