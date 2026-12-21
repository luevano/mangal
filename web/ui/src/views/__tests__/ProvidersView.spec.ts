import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'

const providers = [
  { id: 'mango-mangadex', name: 'MangaDex', version: '1', disabled: false },
  {
    id: 'mango-mangapluscreators',
    name: 'MangaPlusCreators',
    version: '1',
    disabled: false,
    hidden: true
  }
]

describe('ProvidersView', () => {
  afterEach(() => vi.unstubAllGlobals())

  // a hidden provider (not offered anymore) is neither listed nor searchable (MANGA-121)
  it('leaves out the hidden providers', async () => {
    vi.stubGlobal('fetch', async (input: Request) => {
      const out = input.url.endsWith('/v1/providers') ? providers : []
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
    const { default: ProvidersView } = await import('../ProvidersView.vue')
    const pinia = createPinia()
    setActivePinia(pinia)
    useStatus().me = {
      name: 'r',
      kind: 'token',
      scopes: ['read'],
      admin: false,
      hide_unavailable: true
    }
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/providers')
    const w = mount(ProvidersView, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(w.findAll('[data-test=provider]').map((r) => r.text())).toHaveLength(1)
    expect(w.text()).toContain('MangaDex')
    expect(w.text()).not.toContain('MangaPlusCreators')
    expect(w.find('[data-test=open-search-mango-mangapluscreators]').exists()).toBe(false)
  })
})
