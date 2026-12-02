import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'

describe('notifications', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('keeps a pushed toast, not a flashed one; the bell counts the server’s unread', async () => {
    const sent: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'POST') sent.push({ url: input.url, body: JSON.parse(await input.text()) })
      return new Response(JSON.stringify(input.url.endsWith('/unread') ? { count: 3 } : {}), { headers: { 'Content-Type': 'application/json' } })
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
    const { useToasts } = await import('../toasts')
    const { useStatus } = await import('../status')
    const { default: NotificationBell } = await import('@/components/NotificationBell.vue')
    const pinia = createPinia()
    setActivePinia(pinia)
    useStatus().me = { name: 'r', kind: 'user', scopes: ['read', 'progress'], admin: false, hide_unavailable: true }
    const t = useToasts()
    t.flash('success', 'copied')
    t.push('danger', 'not found')
    await flushPromises()
    expect(t.list.map((x) => x.text)).toEqual(['copied', 'not found'])
    expect(sent).toEqual([{ url: 'http://localhost/api/v1/notifications', body: { level: 'error', text: 'not found' } }])

    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/n', name: 'notifications', component: { template: '<div/>' } }] })
    const w = mount(NotificationBell, { global: { plugins: [pinia, router] } })
    await flushPromises()
    expect(w.find('[data-test=unread]').text()).toBe('3')
  })
})
