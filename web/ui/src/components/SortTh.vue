<script setup lang="ts" generic="T">
// SortTh is a useTable column's header: its name sorts by it (again to invert), the funnel
// filters it by its values.
import { computed, ref } from 'vue'
import type { Table } from '@/composables/useTable'

const props = defineProps<{ t: Table<T>; col: string }>()
const open = ref(false)
const c = computed(() => props.t.cols[props.col])
const dir = computed(() => (props.t.sorted.value?.col === props.col ? (props.t.sorted.value.desc ? 'descending' : 'ascending') : undefined))
const values = computed(() => (open.value ? props.t.values(props.col) : []))
const hidden = computed(() => new Set(props.t.hidden(props.col)))

function label(v: string): string {
  return v === '' ? '(none)' : (c.value?.label?.(v) ?? v)
}

function tick(v: string, shown: boolean) {
  const h = new Set(hidden.value)
  if (shown) h.delete(v)
  else h.add(v)
  props.t.setHidden(props.col, [...h])
}

// the menu closes when the focus leaves it (a click elsewhere, tab out)
function blur(e: FocusEvent) {
  if (!(e.currentTarget as HTMLElement).contains(e.relatedTarget as Node | null)) open.value = false
}
</script>

<template>
  <th :aria-sort="c?.sort ? (dir ?? 'none') : undefined" class="text-nowrap">
    <button v-if="c?.sort" type="button" class="btn btn-link p-0 text-reset fw-semibold text-decoration-none align-baseline" :data-test="`sort-${col}`" @click="t.toggleSort(col)">
      <slot />
      <i class="bi ms-1 small" :class="dir === 'ascending' ? 'bi-arrow-up' : dir === 'descending' ? 'bi-arrow-down' : 'bi-arrow-down-up opacity-25'" aria-hidden="true" />
    </button>
    <slot v-else />
    <span v-if="c?.filter" class="dropdown d-inline-block ms-1" @focusout="blur" @keydown.esc="open = false">
      <button
        type="button"
        class="btn btn-link btn-sm p-0 align-baseline"
        :class="hidden.size ? 'text-primary' : 'text-secondary'"
        :aria-expanded="open"
        :aria-label="`filter by ${col}`"
        :title="`filter by ${col}`"
        :data-test="`filter-${col}`"
        @click="open = !open"
      >
        <i class="bi" :class="hidden.size ? 'bi-funnel-fill' : 'bi-funnel'" />
      </button>
      <div v-if="open" class="dropdown-menu show p-2 fw-normal" style="min-width: 12rem; max-height: 60vh; overflow: auto" :data-test="`filter-menu-${col}`">
        <div class="d-flex gap-2 mb-1">
          <button type="button" class="btn btn-sm btn-link p-0" data-test="filter-all" @click="t.setHidden(col, [])">All</button>
          <button type="button" class="btn btn-sm btn-link p-0" data-test="filter-none" @click="t.setHidden(col, values.map((v) => v.value))">None</button>
        </div>
        <label v-for="v in values" :key="v.value" class="form-check d-flex gap-2 mb-0 small">
          <input class="form-check-input" type="checkbox" :checked="!hidden.has(v.value)" :data-test="`filter-value-${v.value}`" @change="tick(v.value, ($event.target as HTMLInputElement).checked)" />
          <span class="form-check-label me-auto">{{ label(v.value) }}</span>
          <span v-if="v.count !== undefined" class="text-secondary">{{ v.count }}</span>
        </label>
      </div>
    </span>
  </th>
</template>
