<script setup lang="ts" generic="T">
import { computed, useSlots } from 'vue'
import type { Table } from '@/composables/useTable'
import DropMenu from '@/components/DropMenu.vue'
import ColumnFilter from '@/components/ColumnFilter.vue'

// a page's filter, the same everywhere: the funnel, the text box (its placeholder says what it
// looks in, fields) and, while anything filters, a red clear joined on the right. The funnel
// opens the page's other filters as tick lists, the same as the columns' funnels: cols (a
// table's columns, each a section) and the slot (sections of the page's own: TickList under
// a dropdown-header); active counts the slot's set ones, clear empties them
const text = defineModel<string>({ default: '' })
const props = defineProps<{ fields: string; table?: Table<T>; cols?: { col: string; title: string }[]; active?: number }>()
const emit = defineEmits<{ clear: [] }>()
const slots = useSlots()
const set = computed(() => (props.cols ?? []).filter((c) => props.table?.hidden(c.col).length).length + (props.active ?? 0))
const hasMenu = computed(() => !!props.cols?.length || !!slots.default)
const filtering = computed(() => !!text.value || !!set.value)
function clear() {
  text.value = ''
  for (const c of props.cols ?? []) props.table?.setHidden(c.col, [])
  emit('clear')
}
</script>

<template>
  <div class="filter-box input-group input-group-sm" role="search" data-test="filter-box">
    <DropMenu v-if="hasMenu" :caret="false" :toggle-class="`btn btn-outline-secondary${filtering ? ' filter-on' : ''}`" title="Filters" menu-class="filter-menu p-2" toggle-test="filter-menu">
      <template #toggle><i class="bi" :class="set ? 'bi-funnel-fill' : 'bi-funnel'" /><span v-if="set" class="ms-1">{{ set }}</span></template>
      <template v-for="c in cols ?? []" :key="c.col">
        <h6 class="dropdown-header px-0">{{ c.title }}</h6>
        <ColumnFilter v-if="table" :t="table" :col="c.col" />
      </template>
      <slot />
    </DropMenu>
    <span v-else class="input-group-text" :class="{ 'filter-on': filtering }" title="Filter"><i class="bi bi-funnel" /></span>
    <input v-model="text" type="search" class="form-control" :placeholder="`(${fields})`" :aria-label="`Filter by ${fields}`" data-test="filter-text" />
    <button v-if="filtering" type="button" class="btn btn-outline-danger" title="Clear every filter" data-test="filter-clear" @click="clear"><i class="bi bi-x-lg" /><i class="bi bi-funnel ms-1" /></button>
  </div>
</template>
