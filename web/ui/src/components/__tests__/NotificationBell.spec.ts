import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { Notification } from '@/api/schemas'

const list: Notification[] = [
  {
    id: 1,
    at: '2026-12-19T10:00:00Z',
    level: 'success',
    category: 'change',
    audience: 'yours',
    text: 'Delete chapter 1 of "Chainsaw Man"',
    read: false,
    subject: { kind: 'op', id: '42' }
  }
]

async function render() {
  vi.stubGlobal('fetch', async (input: Request) => {
    let out: unknown = { count: 1 }
    if (input.method === 'GET' && input.url.includes('/v1/notifications?'))
      out = { total: list.length, notifications: list }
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
  const { default: NotificationBell } = await import('../NotificationBell.vue')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = {
    name: 'r',
    kind: 'token',
    scopes: ['read', 'manage'],
    admin: false,
    hide_unavailable: true
  }
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/library')
  const w = mount(NotificationBell, {
    global: { plugins: [pinia, router] },
    attachTo: document.body
  })
  await w.find('[data-test=bell]').trigger('click')
  await flushPromises()
  return { w, router }
}

describe('NotificationBell', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('an item goes to what it is about, not to the notifications page', async () => {
    const { w, router } = await render()
    await w.find('[data-test=bell-item]').trigger('click')
    // (the routes' views load lazily)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('ops'))
    expect(router.currentRoute.value.query.op).toBe('42')
    expect(w.find('[data-test=bell-item]').exists()).toBe(false)
    w.unmount()
  })

  it('the bell clicked again while open goes to the notifications page', async () => {
    const { w, router } = await render()
    await w.find('[data-test=bell]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('notifications'))
    w.unmount()
  })
})
