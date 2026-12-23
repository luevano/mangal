<script setup lang="ts" generic="T">
import { useI18n } from 'vue-i18n'
import { computed, useSlots, useTemplateRef } from 'vue'
import { vShortcut } from '@/composables/shortcuts'
import type { Table } from '@/composables/useTable'
import FunnelMenu from '@/components/FunnelMenu.vue'
import ColumnFilter from '@/components/ColumnFilter.vue'

const { t } = useI18n()

// a page's filter, the same everywhere: the funnel, the text box (its placeholder says what it
// looks in, fields) and, while anything filters, a red clear joined on the right. The funnel
// opens the page's other filters as tick lists, the same as the columns' funnels: cols (a
// table's columns, each a section) and the slot (sections of the page's own: TickList under
// a dropdown-header); active counts the slot's set ones, clear empties them
const text = defineModel<string>({ default: '' })
const props = defineProps<{
  fields: string
  table?: Table<T>
  cols?: { col: string; title: string }[]
  active?: number
}>()
const emit = defineEmits<{ clear: [] }>()
const slots = useSlots()
const box = useTemplateRef<HTMLInputElement>('box')
const set = computed(
  () =>
    (props.cols ?? []).filter((c) => props.table?.hidden(c.col).length).length + (props.active ?? 0)
)
const hasMenu = computed(() => !!props.cols?.length || !!slots.default)
const filtering = computed(() => !!text.value || !!set.value)
function clear() {
  text.value = ''
  for (const c of props.cols ?? []) props.table?.setHidden(c.col, [])
  emit('clear')
}
</script>

<template>
  <div
    v-shortcut="{ keys: 'f', what: t('shortcuts.find'), run: () => (box?.focus(), box?.select()) }"
    class="filter-box input-group input-group-sm"
    role="search"
    data-test="filter-box"
  >
    <FunnelMenu
      v-if="hasMenu"
      :count="set"
      :on="filtering"
      :title="t('filter.filters')"
      toggle-test="filter-menu"
    >
      <template v-for="c in cols ?? []" :key="c.col">
        <h6 class="dropdown-header px-0">{{ c.title }}</h6>
        <ColumnFilter v-if="table" :t="table" :col="c.col" />
      </template>
      <slot />
    </FunnelMenu>
    <span
      v-else
      class="input-group-text"
      :class="{ 'filter-on': filtering }"
      :title="t('filter.filter')"
      ><i class="bi bi-funnel"
    /></span>
    <input
      v-model="text"
      ref="box"
      type="search"
      class="form-control"
      :placeholder="`(${fields})`"
      :aria-label="t('filter.by', { fields })"
      data-test="filter-text"
    />
    <button
      v-if="filtering"
      type="button"
      class="btn btn-outline-danger"
      :title="t('filter.clear')"
      data-test="filter-clear"
      @click="clear"
    >
      <i class="bi bi-x-lg" /><i class="bi bi-funnel ms-1" />
    </button>
  </div>
</template>
