<script setup lang="ts" generic="T">
import { computed } from 'vue'
import type { Table } from '@/composables/useTable'
import TickList from '@/components/TickList.vue'

// a useTable column's values to tick (its funnel's menu, a filter box's section); read when
// it's shown (the menus show it only open)
const props = defineProps<{ t: Table<T>; col: string }>()
const c = computed(() => props.t.cols[props.col])
const label = (v: string) => (v === '' ? '(none)' : (c.value?.label?.(v) ?? v))
const options = computed(() =>
  props.t.values(props.col).map((v) => ({
    ...v,
    label: label(v.value),
    provider: c.value?.provider && v.value ? v.value : undefined
  }))
)
</script>

<template>
  <TickList
    :options="options"
    :off="t.hidden(col)"
    :data-test="`filter-menu-${col}`"
    @set="(off) => t.setHidden(col, off)"
  />
</template>
