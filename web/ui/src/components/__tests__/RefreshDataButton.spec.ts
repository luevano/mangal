import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

async function setup(scopes: string[], answer: () => Response) {
  setActivePinia(createPinia())
  const posts: string[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    posts.push(`${input.method} ${input.url}`)
    return answer()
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
  const { useToasts } = await import('@/stores/toasts')
  const { default: RefreshDataButton } = await import('../RefreshDataButton.vue')
  const w = mount(RefreshDataButton, { props: { provider: 'mango-mangadex', mangaId: 'a b' } })
  return { w, posts, toasts: useToasts() }
}

describe('RefreshDataButton', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('is hidden without manage', async () => {
    const { w } = await setup(
      ['read', 'progress', 'browse', 'download'],
      () => new Response(null, { status: 204 })
    )
    expect(w.find('[data-test=refresh-data]').exists()).toBe(false)
  })

  it('refreshes and tells', async () => {
    const { w, posts } = await setup(
      ['read', 'progress', 'browse', 'download', 'manage'],
      () => new Response(null, { status: 204 })
    )
    await w.find('[data-test=refresh-data]').trigger('click')
    await flushPromises()
    expect(posts).toEqual([
      'POST http://localhost/api/v1/providers/mango-mangadex/manga/refresh?manga_id=a%20b'
    ])
    expect(w.emitted('refreshed')).toHaveLength(1)
  })

  it('shows the cooldown', async () => {
    const error = {
      error: 'refreshed recently, it can be refreshed again in 29m12s',
      code: 'rate_limited'
    }
    const { w, toasts } = await setup(['read', 'progress', 'browse', 'download', 'manage'], () =>
      Response.json(error, { status: 429, headers: { 'Retry-After': '1752' } })
    )
    await w.find('[data-test=refresh-data]').trigger('click')
    await flushPromises()
    expect(w.emitted('refreshed')).toBeUndefined()
    expect(toasts.list.map((t) => t.text).join()).toContain('refreshed again in 29m12s')
    expect(w.find('[data-test=refresh-data]').attributes('disabled')).toBeUndefined()
  })
})
