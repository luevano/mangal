<script setup lang="ts" generic="T">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Table } from '@/composables/useTable'

// in the row over a table (nothing above a table may push it down): how many rows its columns' filters hide (kept in the address, so they last a
// reload), and the way back
const props = defineProps<{ table: Table<T>; total: number }>()
const { t } = useI18n()
const hidden = computed(() =>
  props.table.filtering.value ? props.total - props.table.rows.value.length : 0
)
function clear() {
  for (const c of Object.keys(props.table.cols)) props.table.setHidden(c, [])
}
</script>

<template>
  <button
    v-if="hidden > 0"
    type="button"
    class="btn btn-sm btn-outline-secondary text-nowrap"
    :title="t('filter.show_all', { n: hidden }, hidden)"
    :aria-label="t('filter.show_all', { n: hidden }, hidden)"
    data-test="show-hidden"
    @click="clear"
  >
    <i class="bi bi-funnel-fill text-primary me-1" />{{ hidden }}<i class="bi bi-x-lg ms-1" />
  </button>
</template>
