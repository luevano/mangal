import { computed, type Ref } from 'vue'
import { useRoute, useRouter, type LocationQuery } from 'vue-router'
import { patchQuery } from './useQueryRef'

type Sortable = string | number | boolean | null | undefined

export interface Column<T> {
  // what the column sorts by (none: not sortable)
  sort?: (r: T) => Sortable
  // the column its sort goes on by (volume, then number): marked so in the header
  then?: string
  // the values a row has in the column for its filter (several for a list, like a manga's sources)
  filter?: (r: T) => string | string[] | null | undefined
  // a filter value as shown (a provider's name for its id)
  label?: (v: string) => string
  // every value it can have: listed even when no row has it (a table the server filters
  // pages its rows, so only these and the page's are known)
  all?: () => string[] | undefined
  // how many rows each value has, from the server when it filters (a value missing has none)
  counts?: () => Record<string, number> | undefined
  // its values are provider ids: listed with their icons
  provider?: boolean
}

export interface Table<T> {
  rows: Ref<T[]>
  cols: Record<string, Column<T>>
  sorted: Ref<{ col: string; desc: boolean } | undefined>
  // what the server sorts and filters by: sort=-col, each column's hidden values (none: undefined)
  server: Ref<{ sort?: string; hide: Record<string, string[] | undefined> }>
  // a column filter hides something
  filtering: Ref<boolean>
  toggleSort(col: string): void
  values(col: string): { value: string; count?: number }[]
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
// apart), so a reload or a shared link keeps it. With server, the server sorts and filters (the
// view sends server's params): the rows are the list as it is. defaultSort (col, -col for
// descending) is the order without a sort in the query, shown like a chosen one. match is the
// page's own filter (its text box): taken here, so the values it leaves no row for stay listed.
export function useTable<T>(
  list_: Ref<T[] | undefined>,
  cols: Record<string, Column<T>>,
  prefix = '',
  server = false,
  defaultSort: string | (() => string) = '',
  match?: (r: T) => boolean
): Table<T> {
  const route = useRoute()
  const router = useRouter()
  const sortKey = `${prefix}sort`
  const hideKey = (col: string) => `${prefix}hide.${col}`

  const sorted = computed(() => {
    const q = route.query[sortKey]
    const s =
      typeof q === 'string' && q ? q : typeof defaultSort === 'string' ? defaultSort : defaultSort()
    if (!s) return undefined
    const desc = s.startsWith('-')
    const col = desc ? s.slice(1) : s
    return cols[col]?.sort ? { col, desc } : undefined
  })

  function hidden(col: string): string[] {
    return list(route.query[hideKey(col)])
  }

  const replace = (changes: Record<string, string | string[] | undefined>) =>
    patchQuery(router, changes)

  function toggleSort(col: string) {
    const s = sorted.value
    replace({ [sortKey]: s?.col === col && !s.desc ? `-${col}` : col })
  }

  function setHidden(col: string, values: string[]) {
    replace({ [hideKey(col)]: values })
  }

  // the rows past match and every filter but the column's own: what its values count
  function passing(skip?: string): T[] {
    const hides = Object.keys(cols)
      .filter((c) => c !== skip && cols[c]!.filter)
      .map((c) => ({ c: cols[c]!, hide: new Set(hidden(c)) }))
      .filter((h) => h.hide.size)
    return (list_.value ?? []).filter(
      (r) =>
        (!match || match(r)) && hides.every((h) => valuesOf(h.c, r).some((v) => !h.hide.has(v)))
    )
  }

  function values(col: string): { value: string; count?: number }[] {
    const c = cols[col]
    if (!c?.filter) return []
    const byLabel = (a: { value: string }, b: { value: string }) =>
      compare(c.label?.(a.value) ?? a.value, c.label?.(b.value) ?? b.value)
    if (server) {
      // the page's counts aren't the list's: only the server's show
      const counts = c.counts?.()
      const vs = new Set([
        ...(c.all?.() ?? []),
        ...(list_.value ?? []).flatMap((r) => valuesOf(c, r)),
        ...hidden(col)
      ])
      return [...vs]
        .map((value) => (counts ? { value, count: counts[value] ?? 0 } : { value }))
        .sort(byLabel)
    }
    // every value of the list stays, at 0 when the other filters leave it no row
    const counts = new Map<string, number>()
    for (const r of list_.value ?? []) for (const v of valuesOf(c, r)) counts.set(v, 0)
    for (const r of passing(col))
      for (const v of new Set(valuesOf(c, r))) counts.set(v, (counts.get(v) ?? 0) + 1)
    // so do a hidden one no row has anymore (to tick it back) and the ones it can have
    for (const v of [...hidden(col), ...(c.all?.() ?? [])]) if (!counts.has(v)) counts.set(v, 0)
    return [...counts.entries()].map(([value, count]) => ({ value, count })).sort(byLabel)
  }

  const serverParams = computed(() => {
    const s = sorted.value
    const hide: Record<string, string[] | undefined> = {}
    for (const c of Object.keys(cols))
      if (cols[c]!.filter) hide[c] = hidden(c).length ? hidden(c) : undefined
    return { sort: s && `${s.desc ? '-' : ''}${s.col}`, hide }
  })
  const filtering = computed(() => Object.values(serverParams.value.hide).some((h) => h))

  const rows = computed(() => {
    if (server) return list_.value ?? []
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

  return {
    rows,
    cols,
    sorted,
    server: serverParams,
    filtering,
    toggleSort,
    values,
    hidden,
    setHidden
  }
}
