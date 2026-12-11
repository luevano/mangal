import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { LibraryManga } from '@/api/schemas'

const mangas: LibraryManga[] = [
  { id: 1, title: 'Berserk', path: '/lib/Berserk', chapters: 3, sources: [], metadata_ids: [{ source: 'al', id: '30', origin: 'automatic', score: 0.72 }, { source: 'kt', id: '7' }] },
  { id: 2, title: 'Monster', path: '/lib/Monster', chapters: 1, sources: [], metadata_ids: [{ source: 'al', id: '31' }] }
]

async function render(scopes: string[] = ['read']) {
  const sent: { url: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    if (input.method === 'POST') sent.push({ url: input.url, body: JSON.parse(await input.text()) })
    let out: unknown = {}
    if (input.method === 'GET' && input.url.includes('/v1/library/mangas')) out = { total: mangas.length, mangas, providers: [] }
    if (input.method === 'POST') out = { applied: false, plan: { kind: 'rewrite-metadata', lines: ['1 Berserk: Series "Berserk" -> "Berserk Deluxe"'], hash: 'h' } }
    return new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } })
  })
  const NativeRequest = globalThis.Request
  vi.stubGlobal(
    'Request',
    class extends NativeRequest {
      constructor(input: RequestInfo | URL, init?: RequestInit) {
        super(typeof input === 'string' && input.startsWith('/') ? `http://localhost${input}` : input, init)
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
})
