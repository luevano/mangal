<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { TrashFolder } from '@/api/schemas'
import FileChip from '@/components/FileChip.vue'
import PlanRow from '@/components/plan/PlanRow.vue'
import PlanRows from '@/components/plan/PlanRows.vue'
import { size } from '@/composables/format'

// what a trash batch holds: the folders its files were in, each opening to its files when
// they're there (list)
defineProps<{ folders: TrashFolder[] }>()
const { t } = useI18n()
</script>

<template>
  <PlanRows class="mb-0">
    <PlanRow
      v-for="f in folders"
      :key="f.path"
      :expandable="!!f.list"
      :opened="folders.length === 1"
    >
      <template #title
        ><FileChip v-if="f.path" :path="f.path" /><span v-else class="text-secondary">{{
          t('trash.loose')
        }}</span></template
      >
      <template #badges
        ><span v-if="f.chapters" class="badge text-bg-light border">{{
          t('plan.chapters_n', { n: f.chapters }, f.chapters)
        }}</span
        ><span v-if="f.files > f.chapters" class="badge text-bg-light border">{{
          t('trash.others', { n: f.files - f.chapters }, f.files - f.chapters)
        }}</span
        ><span class="small text-secondary text-nowrap">{{ size(f.size) }}</span></template
      >
      <template v-if="f.list" #default>
        <div v-for="x in f.list" :key="x.path" class="d-flex gap-2" data-test="trash-file">
          <FileChip :path="x.path" />
          <span class="ms-auto text-secondary text-nowrap">{{ size(x.size) }}</span>
        </div>
      </template>
    </PlanRow>
  </PlanRows>
</template>
