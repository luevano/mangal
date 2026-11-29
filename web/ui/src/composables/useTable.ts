import { computed, type Ref } from 'vue'
import { useRoute, useRouter, type LocationQuery } from 'vue-router'

type Sortable = string | number | boolean | null | undefined

export interface Column<T> {
  // what the column sorts by (none: not sortable)
  sort?: (r: T) => Sortable
  // the values a row has in the column for its filter (several for a list, like a manga's sources)
  filter?: (r: T) => string | string[] | null | undefined
  // a filter value as shown (a provider's name for its id)
  label?: (v: string) => string
}

export interface Table<T> {
  rows: Ref<T[]>
  cols: Record<string, Column<T>>
  sorted: Ref<{ col: string; desc: boolean } | undefined>
  toggleSort(col: string): void
  values(col: string): { value: string; count: number }[]
  hidden(col: string): string[]
  setHidden(col: string, values: string[]): void
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' })

// compare sorts numbers as numbers, the rest as text (numbers in it too), empty last.
export function compare(a: Sortable, b: Sortable): number {
  const empty = (v: Sortable) => v === undefined || v === null || v === ''
  if (empty(a) || empty(b)) return empty(a) ? (empty(b) ? 0 : 1) : -1
  if (typeof a === 'number' && typeof b === 'number') return a - b
  return collator.compare(String(a), String(b))
}

function list(v: LocationQuery[string] | undefined): string[] {
  if (v === undefined || v === null) return []
  return (Array.isArray(v) ? v : [v]).filter((x): x is string => x !== null)
}

function valuesOf<T>(c: Column<T>, r: T): string[] {
  const v = c.filter?.(r)
  const vs = Array.isArray(v) ? v : [v]
  return vs.length ? vs.map((x) => x ?? '') : ['']
}

// useTable sorts a list by a column (a header click, again to invert) and filters it by the
// values of its columns (a checkbox per value present, Excel's way), in the browser; the state
// is in the route's query (sort=-col, hide.col=value per hidden value; a prefix tells two tables
// apart), so a reload or a shared link keeps it.
export function useTable<T>(list_: Ref<T[] | undefined>, cols: Record<string, Column<T>>, prefix = ''): Table<T> {
  const route = useRoute()
  const router = useRouter()
  const sortKey = `${prefix}sort`
  const hideKey = (col: string) => `${prefix}hide.${col}`

  const sorted = computed(() => {
    const s = route.query[sortKey]
    if (typeof s !== 'string' || !s) return undefined
    const desc = s.startsWith('-')
    const col = desc ? s.slice(1) : s
    return cols[col]?.sort ? { col, desc } : undefined
  })

  function hidden(col: string): string[] {
    return list(route.query[hideKey(col)])
  }

  function replace(changes: Record<string, string | string[] | undefined>) {
    const query: LocationQuery = { ...route.query }
    for (const [k, v] of Object.entries(changes)) {
      if (v === undefined || (Array.isArray(v) && !v.length)) delete query[k]
      else query[k] = v
    }
    router.replace({ query })
  }

  function toggleSort(col: string) {
    const s = sorted.value
    replace({ [sortKey]: s?.col === col && !s.desc ? `-${col}` : col })
  }

  function setHidden(col: string, values: string[]) {
    replace({ [hideKey(col)]: values })
  }

  // the rows past every filter but the column's own: its values are the ones left to pick
  function passing(skip?: string): T[] {
    const hides = Object.keys(cols)
      .filter((c) => c !== skip && cols[c]!.filter)
      .map((c) => ({ c: cols[c]!, hide: new Set(hidden(c)) }))
      .filter((h) => h.hide.size)
    return (list_.value ?? []).filter((r) => hides.every((h) => valuesOf(h.c, r).some((v) => !h.hide.has(v))))
  }

  function values(col: string) {
    const c = cols[col]
    if (!c?.filter) return []
    const counts = new Map<string, number>()
    for (const r of passing(col)) for (const v of new Set(valuesOf(c, r))) counts.set(v, (counts.get(v) ?? 0) + 1)
    // a hidden value stays listed (to tick it back) even when nothing else has it
    for (const v of hidden(col)) if (!counts.has(v)) counts.set(v, 0)
    return [...counts.entries()].map(([value, count]) => ({ value, count })).sort((a, b) => compare(c.label?.(a.value) ?? a.value, c.label?.(b.value) ?? b.value))
  }

  const rows = computed(() => {
    const out = passing()
    const s = sorted.value
    if (!s) return out
    const by = cols[s.col]!.sort!
    // stable: equal rows keep the list's order
    return out
      .map((r, i) => ({ r, i, k: by(r) }))
      .sort((a, b) => {
        const empty = (v: Sortable) => v === undefined || v === null || v === ''
        if (empty(a.k) !== empty(b.k)) return empty(a.k) ? 1 : -1
        return (s.desc ? compare(b.k, a.k) : compare(a.k, b.k)) || a.i - b.i
      })
      .map((x) => x.r)
  })

  return { rows, cols, sorted, toggleSort, values, hidden, setHidden }
}
