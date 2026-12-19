import { computed, ref, watch, type Ref } from 'vue'

// useSelection is a table's ticked rows, by key: of the rows shown (a filter drops the ones it
// hides), select-all over the selectable ones
export function useSelection<T>(
  rows: Ref<T[]>,
  key: (row: T) => string | number,
  selectable: (row: T) => boolean = () => true
) {
  const selected = ref(new Set<string | number>())
  const pickable = computed(() => rows.value.filter(selectable))
  const allSelected = computed(
    () => pickable.value.length > 0 && pickable.value.every((r) => selected.value.has(key(r)))
  )
  const some = computed(() => selected.value.size > 0 && !allSelected.value)
  watch(rows, (now) => {
    const shown = new Set(now.map(key))
    if ([...selected.value].some((k) => !shown.has(k)))
      selected.value = new Set([...selected.value].filter((k) => shown.has(k)))
  })
  const has = (row: T) => selected.value.has(key(row))
  function toggle(row: T) {
    const s = new Set(selected.value)
    if (!s.delete(key(row))) s.add(key(row))
    selected.value = s
  }
  function toggleAll() {
    // as Gmail's: any selection clears, none selects every row
    selected.value = selected.value.size ? new Set() : new Set(pickable.value.map(key))
  }
  const set = (list: T[]) => (selected.value = new Set(list.map(key)))
  const clear = () => (selected.value = new Set())
  return { selected, allSelected, some, has, toggle, toggleAll, set, clear }
}
