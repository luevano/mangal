import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { LibraryManga } from '@/api/schemas'

const mangas: LibraryManga[] = [
  {
    id: 1,
    title: 'Berserk',
    slug: 'berserk',
    path: '/lib/Berserk',
    chapters: 3,
    sources: [],
    metadata_ids: [
      { source: 'al', id: '30', origin: 'automatic', score: 0.72 },
      { source: 'kt', id: '7' }
    ]
  },
  {
    id: 2,
    title: 'Monster',
    slug: 'monster',
    path: '/lib/Monster',
    chapters: 1,
    sources: [],
    metadata_ids: [{ source: 'al', id: '31' }]
  }
]

async function render(scopes: string[] = ['read']) {
  const sent: { url: string; body: unknown }[] = []
  // the API client sends a Request, change() a path and init
  vi.stubGlobal('fetch', async (req: Request | string, init?: RequestInit) => {
    const input = typeof req === 'string' ? new Request(req, init) : req
    if (input.method === 'POST') sent.push({ url: input.url, body: JSON.parse(await input.text()) })
    let out: unknown = {}
    if (input.url.includes('/v1/metadata')) out = []
    if (input.method === 'GET' && input.url.includes('/v1/library/mangas'))
      out = { total: mangas.length, mangas, providers: [] }
    if (input.method === 'POST')
      out = {
        applied: false,
        plan: {
          kind: 'rewrite-metadata',
          lines: ['1 Berserk: Series "Berserk" -> "Berserk Deluxe"'],
          hash: 'h'
        }
      }
    return new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } })
  })
  const NativeRequest = globalThis.Request
  vi.stubGlobal(
    'Request',
    class extends NativeRequest {
      constructor(input: RequestInfo | URL, init?: RequestInit) {
        super(
          typeof input === 'string' && input.startsWith('/') ? `http://localhost${input}` : input,
          init
        )
      }
    }
  )
  vi.resetModules()
  const { default: LibraryView } = await import('../LibraryView.vue')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = { name: 'r', kind: 'token', scopes, admin: false, hide_unavailable: true }
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/library')
  const w = mount(LibraryView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { w, sent }
}

describe('LibraryView', () => {
  afterEach(() => vi.unstubAllGlobals())

  it("shows an unapproved search binding's score in the list's compact badges", async () => {
    const { w } = await render()
    const pills = w.findAll('[data-test="match-pill"]')
    expect(pills.map((p) => p.text())).toEqual(['72%'])
  })

  it('rewrites the metadata of the selected mangas, for who may', async () => {
    expect((await render()).w.find('[data-test=select-all]').exists()).toBe(false)
    const { w, sent } = await render(['read', 'manage'])
    const boxes = w.findAll('[data-test=select-manga]')
    await boxes[0]!.setValue(true)
    await boxes[1]!.setValue(true)
    // the count stays, the selection after it
    expect(w.find('[data-test=library-count]').text()).toMatch(
      /^\d+ manga\s+· 2 selected\s+Rewrite metadata\s*Lay out by volume$/
    )
    await w.find('[data-test=rewrite-selected]').trigger('click')
    await flushPromises()
    expect(sent).toEqual([
      { url: 'http://localhost/api/v1/library/rewrite-metadata', body: { mangas: [1, 2] } }
    ])
  })

  it("shows each manga's health count, leading to its findings", async () => {
    const { w } = await render(['read', 'manage'])
    useStatus().status = {
      health: { warnings: 3, errors: 1, checked: '', mangas: [{ id: 2, errors: 1, warnings: 2 }] }
    } as never
    await flushPromises()
    const badges = w.findAll('[data-test=health-badge]')
    expect(badges.map((b) => [b.text(), b.attributes('href')])).toEqual([['3', '/health?manga=2']])
  })
})
