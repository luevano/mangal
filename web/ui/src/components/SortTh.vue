<script setup lang="ts" generic="T">
import { useI18n } from 'vue-i18n'
// SortTh is a useTable column's header: its name sorts by it (again to invert), the funnel
// filters it by its values. With columns (useColumns) its width is the user's: its right edge
// drags it, a double click fits it, and without a slot the header is its column's label (or icon).
import { computed } from 'vue'
import type { Columns } from '@/composables/useColumns'
import type { Table } from '@/composables/useTable'
import DropMenu from '@/components/DropMenu.vue'
import ColumnFilter from '@/components/ColumnFilter.vue'
const i18n = useI18n()

const props = defineProps<{ t: Table<T>; col: string; columns?: Columns }>()
const c = computed(() => props.t.cols[props.col])
const dir = computed(() =>
  props.t.sorted.value?.col === props.col
    ? props.t.sorted.value.desc
      ? 'descending'
      : 'ascending'
    : undefined
)
// sorted by two columns at once: 1 on the first's header, 2 on the second's
const next = computed(() => {
  const s = props.t.sorted.value
  const second = s && props.t.cols[s.col]?.then
  return !second ? 0 : s.col === props.col ? 1 : second === props.col ? 2 : 0
})
const arrow = computed(() => {
  const s = props.t.sorted.value
  return !s || (s.col !== props.col && next.value !== 2)
    ? 'bi-arrow-down-up opacity-25'
    : s.desc
      ? 'bi-arrow-down'
      : 'bi-arrow-up'
})
const hidden = computed(() => new Set(props.t.hidden(props.col)))
const width = computed(() => props.columns?.width(props.col))
const def = computed(() => props.columns?.all.value.find((d) => d.id === props.col))

function resize(e: PointerEvent) {
  const handle = e.target as HTMLElement
  const start = e.clientX - handle.closest('th')!.offsetWidth
  handle.setPointerCapture(e.pointerId)
  handle.classList.add('active')
  const move = (ev: PointerEvent) => props.columns?.setWidth(props.col, ev.clientX - start)
  handle.addEventListener('pointermove', move)
  handle.addEventListener(
    'pointerup',
    () => {
      handle.removeEventListener('pointermove', move)
      handle.classList.remove('active')
    },
    { once: true }
  )
}

// the edge's line reaches the table's bottom
function lineTo(e: PointerEvent) {
  const handle = e.target as HTMLElement
  const table = handle.closest('table')
  if (table)
    handle.style.setProperty(
      '--line-h',
      `${table.getBoundingClientRect().bottom - handle.getBoundingClientRect().bottom}px`
    )
}
</script>

<template>
  <th
    :aria-sort="c?.sort ? (dir ?? 'none') : undefined"
    class="text-nowrap"
    :class="{ 'col-sized': columns }"
    :style="
      width ? { width: `${width}px`, minWidth: `${width}px`, maxWidth: `${width}px` } : undefined
    "
  >
    <button
      v-if="c?.sort"
      type="button"
      class="btn btn-link p-0 text-reset fw-semibold text-decoration-none align-baseline"
      :title="next ? i18n.t(next === 1 ? 'app.sort_first' : 'app.sort_second') : undefined"
      :data-test="`sort-${col}`"
      @click="t.toggleSort(col)"
    >
      <slot
        ><i v-if="def?.icon" class="bi" :class="def.icon" :title="def.label" /><template v-else>{{
          def?.label
        }}</template></slot
      >
      <i class="bi ms-1 small" :class="arrow" aria-hidden="true" /><sup
        v-if="next"
        class="sort-rank"
        :data-test="`sort-rank-${col}`"
        >{{ next }}</sup
      >
    </button>
    <slot v-else
      ><i v-if="def?.icon" class="bi" :class="def.icon" :title="def.label" /><template v-else>{{
        def?.label
      }}</template></slot
    >
    <DropMenu
      v-if="c?.filter"
      class="ms-1 align-baseline"
      :toggle-class="`btn btn-link btn-sm p-0 align-baseline ${hidden.size ? 'text-accent' : 'text-secondary'}`"
      :caret="false"
      menu-class="p-2 fw-normal filter-menu"
      :title="`filter by ${col}`"
      :toggle-label="`filter by ${col}`"
      :toggle-test="`filter-${col}`"
    >
      <template #toggle
        ><i class="bi" :class="hidden.size ? 'bi-funnel-fill' : 'bi-funnel'"
      /></template>
      <ColumnFilter :t="t" :col="col" />
    </DropMenu>
    <span
      v-if="columns"
      class="col-resize"
      :title="i18n.t('app.resize')"
      @pointerenter="lineTo"
      @pointerdown.prevent="resize"
      @dblclick="columns.setWidth(col)"
    />
  </th>
</template>

<style scoped>
.sort-rank {
  font-size: 0.65em;
  color: var(--mg-accent);
}
</style>
