import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const list = {
  manga: 7,
  default: 'pinned',
  covers: [
    {
      id: 2,
      source: 'al',
      file: 'al-bbb.jpg',
      hash: 'bbb',
      size: 2048,
      width: 460,
      height: 650,
      added: '2026-12-12T10:00:00Z'
    },
    {
      id: 1,
      source: 'mango-mangadex',
      file: 'mango-mangadex-aaa.jpg',
      hash: 'aaa',
      size: 1024,
      added: '2026-12-01T10:00:00Z',
      active: true
    }
  ]
}

async function setup(scopes: string[]) {
  setActivePinia(createPinia())
  const calls: string[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    calls.push(`${input.method} ${new URL(input.url).pathname}`)
    if (input.url.includes('/covers')) return Response.json(list)
    return Response.json([])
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
  const { useStatus } = await import('@/stores/status')
  useStatus().me = { name: 'ana', kind: 'user', scopes, admin: false, hide_unavailable: true }
  const { usePlan } = await import('@/stores/plan')
  const { default: CoversPanel } = await import('../CoversPanel.vue')
  const w = mount(CoversPanel, { props: { manga: 7, title: 'Berserk' } })
  await flushPromises()
  return { w, calls, plan: usePlan() }
}

describe('CoversPanel', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists the covers, the one in use marked, read only without manage', async () => {
    const { w, calls } = await setup(['read'])
    expect(calls).toContain('GET /api/v1/library/mangas/7/covers')
    const cards = w.findAll('[data-test=cover]')
    expect(cards).toHaveLength(2)
    expect(cards[0]!.text()).toContain('AniList')
    expect(cards[0]!.text()).toContain('460×650')
    expect(cards[1]!.find('[data-test=active-cover]').exists()).toBe(true)
    expect(w.find('[data-test=use-cover]').exists()).toBe(false)
    expect(w.find('[data-test=open-add-covers]').exists()).toBe(false)
    expect(w.find('[data-test=cover-precedence]').exists()).toBe(false)
  })

  it('use this opens the plan, fetch asks every source', async () => {
    const { w, calls, plan } = await setup(['read', 'manage'])
    const open = vi.spyOn(plan, 'open').mockResolvedValue()
    await w.find('[data-test=use-cover]').trigger('click')
    expect(open).toHaveBeenCalledWith(
      expect.objectContaining({ title: 'Use this cover for Berserk', verb: 'Use' })
    )
    await w.find('[data-test=open-add-covers]').trigger('click')
    await flushPromises()
    await w.find('[data-test=fetch-covers]').trigger('click')
    await flushPromises()
    expect(calls).toContain('POST /api/v1/library/mangas/7/covers/fetch')
    expect((w.find('[data-test=cover-precedence]').element as HTMLSelectElement).value).toBe('')
  })
})
