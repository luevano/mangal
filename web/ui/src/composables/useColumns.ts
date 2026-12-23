import { computed, reactive } from 'vue'
import client, { ok } from '@/api/client'
import { useStatus } from '@/stores/status'

type Operation = Parameters<ReturnType<typeof useStatus>['allows']>[0]

// a table's column: perm hides it from those without the operation (its data is theirs to see
// only then); fixed can't be hidden or moved; optional ones are hidden until shown (a function:
// while it says so, what the user picks wins); class is
// its cells' (responsive d-none..., col-fit for as wide as its content); icon (a bi-* class)
// is its header instead of the label, the label its tooltip and its name in the columns menu
export interface ColumnDef {
  id: string
  label: string
  icon?: string
  perm?: Operation
  fixed?: boolean
  optional?: boolean | (() => boolean)
  class?: string
}

// hidden are the columns the user hid, shown the optional ones they showed
interface Layout {
  order: string[]
  hidden: string[]
  shown: string[]
  widths: Record<string, number>
}

// useColumns is a table's columns as the user set them (shown, order, widths), kept as their
// own preference on the server (GET/PUT /v1/me/ui/columns.<key>): the same on every device
export function useColumns(key: string, defs: ColumnDef[]) {
  const st = useStatus()
  const path = { params: { path: { key: `columns.${key}` } } }
  const layout = reactive<Layout>({ order: [], hidden: [], shown: [], widths: {} })
  const strings = (v: unknown) => (Array.isArray(v) ? v.filter((x) => typeof x === 'string') : [])
  let loaded = false
  ok(client.GET('/v1/me/ui/{key}', path))
    .then((r) => {
      const v = r.value as Partial<Layout> | null
      if (v && typeof v === 'object') {
        layout.order = strings(v.order)
        layout.hidden = strings(v.hidden)
        layout.shown = strings(v.shown)
        layout.widths = v.widths && typeof v.widths === 'object' ? { ...v.widths } : {}
      }
    })
    .catch(() => {})
    .finally(() => (loaded = true))

  let timer: ReturnType<typeof setTimeout> | undefined
  function save() {
    if (!loaded) return
    clearTimeout(timer)
    timer = setTimeout(() => {
      const value = changed.value ? { ...layout } : null
      client.PUT('/v1/me/ui/{key}', { ...path, body: { value } }).catch(() => {})
    }, 500)
  }

  const allowed = computed(() => defs.filter((d) => !d.perm || st.allows(d.perm)))
  // every column it may show, in the user's order (new ones where the page puts them)
  const all = computed(() => {
    const ids = allowed.value.map((d) => d.id)
    const order = layout.order.filter((id) => ids.includes(id))
    for (const [i, id] of ids.entries())
      if (!order.includes(id)) order.splice(Math.min(i, order.length), 0, id)
    return order.map((id) => allowed.value.find((d) => d.id === id)!)
  })
  const isHidden = (d: ColumnDef) =>
    !d.fixed &&
    (typeof d.optional === 'function'
      ? layout.hidden.includes(d.id) || (d.optional() && !layout.shown.includes(d.id))
      : d.optional
        ? !layout.shown.includes(d.id)
        : layout.hidden.includes(d.id))
  const shown = computed(() => all.value.filter((d) => !isHidden(d)))
  const changed = computed(
    () =>
      layout.order.length +
        layout.hidden.length +
        layout.shown.length +
        Object.keys(layout.widths).length >
      0
  )

  return {
    all,
    shown,
    hidden: (id: string) => !shown.value.some((d) => d.id === id),
    width: (id: string): number | undefined => layout.widths[id],
    setShown(id: string, on: boolean) {
      const optional = defs.find((d) => d.id === id)?.optional
      const both = typeof optional === 'function'
      const put = (list: 'shown' | 'hidden', add: boolean) =>
        (layout[list] = add
          ? [...new Set([...layout[list], id])]
          : layout[list].filter((x) => x !== id))
      if (both || optional) put('shown', on)
      if (both || !optional) put('hidden', !on)
      save()
    },
    // id to where to is in all
    move(id: string, to: string) {
      const order = all.value.map((d) => d.id).filter((x) => x !== id)
      order.splice(
        order.indexOf(to) +
          (all.value.findIndex((d) => d.id === id) < all.value.findIndex((d) => d.id === to)
            ? 1
            : 0),
        0,
        id
      )
      layout.order = order
      save()
    },
    // undefined: its natural width (a double click on its edge)
    setWidth(id: string, px?: number) {
      const widths = { ...layout.widths }
      if (px === undefined) delete widths[id]
      else widths[id] = Math.max(40, Math.round(px))
      layout.widths = widths
      save()
    },
    reset() {
      layout.order = []
      layout.hidden = []
      layout.shown = []
      layout.widths = {}
      save()
    },
    changed
  }
}

export type Columns = ReturnType<typeof useColumns>
