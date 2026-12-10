<script setup lang="ts" generic="T">
// SortTh is a useTable column's header: its name sorts by it (again to invert), the funnel
// filters it by its values.
import { computed } from 'vue'
import type { Table } from '@/composables/useTable'
import DropMenu from '@/components/DropMenu.vue'
import ColumnFilter from '@/components/ColumnFilter.vue'

const props = defineProps<{ t: Table<T>; col: string }>()
const c = computed(() => props.t.cols[props.col])
const dir = computed(() => (props.t.sorted.value?.col === props.col ? (props.t.sorted.value.desc ? 'descending' : 'ascending') : undefined))
const hidden = computed(() => new Set(props.t.hidden(props.col)))

</script>

<template>
  <th :aria-sort="c?.sort ? (dir ?? 'none') : undefined" class="text-nowrap">
    <button v-if="c?.sort" type="button" class="btn btn-link p-0 text-reset fw-semibold text-decoration-none align-baseline" :data-test="`sort-${col}`" @click="t.toggleSort(col)">
      <slot />
      <i class="bi ms-1 small" :class="dir === 'ascending' ? 'bi-arrow-up' : dir === 'descending' ? 'bi-arrow-down' : 'bi-arrow-down-up opacity-25'" aria-hidden="true" />
    </button>
    <slot v-else />
    <DropMenu
      v-if="c?.filter"
      class="ms-1 align-baseline"
      :toggle-class="`btn btn-link btn-sm p-0 align-baseline ${hidden.size ? 'text-primary' : 'text-secondary'}`"
      :caret="false"
      menu-class="p-2 fw-normal filter-menu"
      :title="`filter by ${col}`"
      :toggle-label="`filter by ${col}`"
      :toggle-test="`filter-${col}`"
    >
      <template #toggle><i class="bi" :class="hidden.size ? 'bi-funnel-fill' : 'bi-funnel'" /></template>
      <ColumnFilter :t="t" :col="col" />
    </DropMenu>
  </th>
</template>
