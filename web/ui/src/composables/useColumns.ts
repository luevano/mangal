import { computed, reactive } from 'vue'
import client, { ok } from '@/api/client'
import { useStatus } from '@/stores/status'

type Operation = Parameters<ReturnType<typeof useStatus>['allows']>[0]

// a table's column: perm hides it from those without the operation (its data is theirs to see
// only then); fixed can't be hidden or moved; class is its cells' (responsive d-none...)
export interface ColumnDef {
  id: string
  label: string
  perm?: Operation
  fixed?: boolean
  class?: string
}

interface Layout {
  order: string[]
  hidden: string[]
  widths: Record<string, number>
}

// useColumns is a table's columns as the user set them (shown, order, widths), kept as their
// own preference on the server (GET/PUT /v1/me/ui/columns.<key>): the same on every device
export function useColumns(key: string, defs: ColumnDef[]) {
  const st = useStatus()
  const path = { params: { path: { key: `columns.${key}` } } }
  const layout = reactive<Layout>({ order: [], hidden: [], widths: {} })
  let loaded = false
  ok(client.GET('/v1/me/ui/{key}', path))
    .then((r) => {
      const v = r.value as Partial<Layout> | null
      if (v && typeof v === 'object') {
        layout.order = Array.isArray(v.order) ? v.order.filter((x) => typeof x === 'string') : []
        layout.hidden = Array.isArray(v.hidden) ? v.hidden.filter((x) => typeof x === 'string') : []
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
      const value = layout.order.length || layout.hidden.length || Object.keys(layout.widths).length ? { ...layout } : null
      client.PUT('/v1/me/ui/{key}', { ...path, body: { value } }).catch(() => {})
    }, 500)
  }

  const allowed = computed(() => defs.filter((d) => !d.perm || st.allows(d.perm)))
  // every column it may show, in the user's order (new ones where the page puts them)
  const all = computed(() => {
    const ids = allowed.value.map((d) => d.id)
    const order = layout.order.filter((id) => ids.includes(id))
    for (const [i, id] of ids.entries()) if (!order.includes(id)) order.splice(Math.min(i, order.length), 0, id)
    return order.map((id) => allowed.value.find((d) => d.id === id)!)
  })
  const shown = computed(() => all.value.filter((d) => d.fixed || !layout.hidden.includes(d.id)))

  return {
    all,
    shown,
    hidden: (id: string) => layout.hidden.includes(id),
    width: (id: string): number | undefined => layout.widths[id],
    setShown(id: string, on: boolean) {
      layout.hidden = on ? layout.hidden.filter((x) => x !== id) : [...new Set([...layout.hidden, id])]
      save()
    },
    // id to where to is in all
    move(id: string, to: string) {
      const order = all.value.map((d) => d.id).filter((x) => x !== id)
      order.splice(order.indexOf(to) + (all.value.findIndex((d) => d.id === id) < all.value.findIndex((d) => d.id === to) ? 1 : 0), 0, id)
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
      layout.widths = {}
      save()
    },
    changed: computed(() => layout.order.length + layout.hidden.length + Object.keys(layout.widths).length > 0)
  }
}

export type Columns = ReturnType<typeof useColumns>
