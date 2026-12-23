import { describe, expect, it, vi } from 'vitest'
import { reactive, ref } from 'vue'
import type { LocationQuery } from 'vue-router'

const route = reactive<{ query: LocationQuery }>({ query: {} })
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({
    currentRoute: { value: route },
    replace: (to: { query: LocationQuery }) => (route.query = to.query)
  })
}))

const { compare, useTable } = await import('../useTable')

interface W {
  title: string
  provider: string
  last?: number
  sources: string[]
}

const list = ref<W[]>([
  { title: 'b 10', provider: 'mangadex', last: 3, sources: ['mangadex'] },
  { title: 'b 9', provider: 'mangapill', sources: ['mangapill', 'mangadex'] },
  { title: 'A', provider: 'mangadex', last: 12, sources: [] }
])

function table(prefix = '') {
  return useTable(
    list,
    {
      title: { sort: (w) => w.title },
      last: { sort: (w) => w.last },
      provider: {
        sort: (w) => w.provider,
        filter: (w) => w.provider,
        label: (v) => v.toUpperCase()
      },
      sources: { filter: (w) => w.sources }
    },
    prefix
  )
}

describe('useTable', () => {
  it('sorts by a column, inverted by a second click, numbers as numbers and empty last', () => {
    route.query = {}
    const t = table()
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 10', 'b 9', 'A'])
    t.toggleSort('title')
    expect(route.query.sort).toBe('title')
    expect(t.rows.value.map((w) => w.title)).toEqual(['A', 'b 9', 'b 10'])
    t.toggleSort('title')
    expect(route.query.sort).toBe('-title')
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 10', 'b 9', 'A'])
    t.toggleSort('last')
    expect(t.rows.value.map((w) => w.last)).toEqual([3, 12, undefined])
    t.toggleSort('last')
    expect(t.rows.value.map((w) => w.last)).toEqual([12, 3, undefined])
    expect(t.sorted.value).toEqual({ col: 'last', desc: true })
    expect(compare(2, 10)).toBeLessThan(0)
  })

  it('shows the default order as sorted, and a click on its column inverts it', () => {
    route.query = {}
    const t = useTable(list, { title: { sort: (w) => w.title } }, '', false, '-title')
    expect(t.sorted.value).toEqual({ col: 'title', desc: true })
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 10', 'b 9', 'A'])
    t.toggleSort('title')
    expect(route.query.sort).toBe('title')
    expect(t.rows.value.map((w) => w.title)).toEqual(['A', 'b 9', 'b 10'])
  })

  it('filters by the values ticked, kept in the query, with every other filter', () => {
    route.query = { other: 'x' }
    const t = table('w.')
    expect(t.values('provider')).toEqual([
      { value: 'mangadex', count: 2 },
      { value: 'mangapill', count: 1 }
    ])
    t.setHidden('provider', ['mangadex'])
    expect(route.query).toEqual({ other: 'x', 'w.hide.provider': ['mangadex'] })
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 9'])
    // a list column passes a row with any shown value; an empty one is "(none)"
    t.setHidden('provider', [])
    t.setHidden('sources', ['mangadex'])
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 9', 'A'])
    expect(t.values('sources').map((v) => v.value)).toEqual(['mangadex', 'mangapill', ''])
    // the other columns' values follow the filters, the column's own stay to tick back
    t.setHidden('sources', ['mangadex', 'mangapill', ''])
    expect(t.rows.value).toEqual([])
    expect(t.values('provider').map((v) => v.count)).toEqual([0, 0])
    expect(t.values('sources').map((v) => v.count)).toEqual([2, 1, 1])
    t.setHidden('sources', [])
    expect(route.query).toEqual({ other: 'x' })
    expect(t.rows.value).toHaveLength(3)
  })

  it("counts past the page's text and the other filters, not its own; 0 stays listed", () => {
    route.query = {}
    const text = ref('b')
    const t = useTable(
      list,
      { provider: { filter: (w) => w.provider }, sources: { filter: (w) => w.sources } },
      '',
      false,
      '',
      (w) => w.title.includes(text.value)
    )
    t.setHidden('provider', ['mangapill'])
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 10'])
    expect(t.values('provider').map((v) => [v.value, v.count])).toEqual([
      ['mangadex', 1],
      ['mangapill', 1]
    ])
    expect(t.values('sources').map((v) => [v.value, v.count])).toEqual([
      ['mangadex', 1],
      ['mangapill', 0],
      ['', 0]
    ])
  })

  it('leaves the sorting and filtering to the server: its params, every value it can have', () => {
    route.query = {}
    const t = useTable(
      list,
      {
        title: { sort: (w) => w.title },
        sources: { filter: (w) => w.sources, all: () => ['mangadex', 'weebcentral'] }
      },
      '',
      true
    )
    expect(t.server.value).toEqual({ sort: undefined, hide: { sources: undefined } })
    t.toggleSort('title')
    t.toggleSort('title')
    t.setHidden('sources', ['gone'])
    expect(t.server.value).toEqual({ sort: '-title', hide: { sources: ['gone'] } })
    expect(t.filtering.value).toBe(true)
    // the rows as the server sent them, the values without the page's counts
    expect(t.rows.value.map((w) => w.title)).toEqual(['b 10', 'b 9', 'A'])
    expect(t.values('sources')).toEqual([
      { value: 'gone' },
      { value: 'mangadex' },
      { value: 'mangapill' },
      { value: 'weebcentral' },
      { value: '' }
    ])
    // with the server's own counts of the whole list, those: a value without one has none
    const counted = useTable(
      list,
      {
        sources: {
          filter: (w) => w.sources,
          all: () => ['mangadex', 'weebcentral'],
          counts: () => ({ mangadex: 140, '': 2 })
        }
      },
      '',
      true
    )
    expect(counted.values('sources')).toContainEqual({ value: 'mangadex', count: 140 })
    expect(counted.values('sources')).toContainEqual({ value: 'weebcentral', count: 0 })
  })
})
