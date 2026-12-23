import { computed, ref, watch, type Ref } from 'vue'

// between is the part of a list from one key to another, in either order; none when one isn't
// in it
export function between<T>(
  list: T[],
  key: (item: T) => string | number,
  a: string | number,
  b: string | number
): T[] {
  const i = list.findIndex((x) => key(x) === a)
  const j = list.findIndex((x) => key(x) === b)
  return i < 0 || j < 0 ? [] : list.slice(Math.min(i, j), Math.max(i, j) + 1)
}

// useSelection is a table's ticked rows, by key: of the rows shown (a filter drops the ones it
// hides), select-all over the selectable ones. SelectBox is a row's box
export function useSelection<T>(
  rows: Ref<T[]>,
  key: (row: T) => string | number,
  selectable: (row: T) => boolean = () => true
) {
  const selected = ref(new Set<string | number>())
  // where a range starts: the last row ticked or unticked by itself, and the selection then
  let from: { key: string | number; base: Set<string | number> } | undefined
  const pickable = computed(() => rows.value.filter(selectable))
  const allSelected = computed(
    () => pickable.value.length > 0 && pickable.value.every((r) => selected.value.has(key(r)))
  )
  const some = computed(() => selected.value.size > 0 && !allSelected.value)
  function put(s: Set<string | number>) {
    from = undefined
    selected.value = s
  }
  watch(rows, (now) => {
    const shown = new Set(now.map(key))
    if ([...selected.value].some((k) => !shown.has(k)))
      put(new Set([...selected.value].filter((k) => shown.has(k))))
  })
  const has = (row: T) => selected.value.has(key(row))
  // range (shift): the rows from the last one clicked to this one get its state; another
  // shift-click moves the range's end, as in a file manager
  function toggle(row: T, range = false) {
    const k = key(row)
    const list = range && from ? between(pickable.value, key, from.key, k) : []
    if (list.length && from) {
      const s = new Set(from.base)
      const on = s.has(from.key)
      for (const r of list) {
        if (on) s.add(key(r))
        else s.delete(key(r))
      }
      selected.value = s
      return
    }
    const s = new Set(selected.value)
    if (!s.delete(k)) s.add(k)
    selected.value = s
    from = { key: k, base: s }
  }
  // as Gmail's: any selection clears, none selects every row
  const toggleAll = () => put(selected.value.size ? new Set() : new Set(pickable.value.map(key)))
  const set = (list: T[]) => put(new Set(list.map(key)))
  const clear = () => put(new Set())
  return { selected, allSelected, some, has, toggle, toggleAll, set, clear }
}
