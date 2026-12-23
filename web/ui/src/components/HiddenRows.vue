<script setup lang="ts" generic="T">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { Table } from '@/composables/useTable'

// above a table: how many rows its columns' filters hide (kept in the address, so they last a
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
  <div
    v-if="hidden > 0"
    class="d-flex align-items-center gap-2 small text-secondary mb-1"
    data-test="hidden-rows"
  >
    <i class="bi bi-funnel-fill text-primary" />{{ t('filter.hidden', { n: hidden }, hidden) }}
    <button
      type="button"
      class="btn btn-sm btn-outline-secondary py-0"
      data-test="show-hidden"
      @click="clear"
    >
      {{ t('filter.show_all') }}
    </button>
  </div>
</template>
