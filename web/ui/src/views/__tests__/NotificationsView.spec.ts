import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { Notification } from '@/api/schemas'

const list: Notification[] = [
  { id: 2, at: '2026-12-02T10:00:00Z', level: 'error', text: 'Berserk: not found', server: false, read: false },
  { id: 1, at: '2026-12-01T10:00:00Z', level: 'success', text: 'Berserk: 2 new chapters', server: true, read: true }
]

async function render() {
  const sent: { url: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    if (input.method === 'POST') sent.push({ url: input.url, body: JSON.parse(await input.text()) })
    let out: unknown = { count: 1 }
    if (input.method === 'GET' && input.url.endsWith('/v1/notifications')) out = list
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
  vi.stubGlobal('confirm', () => true)
  vi.resetModules()
  const { default: NotificationsView } = await import('../NotificationsView.vue')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = { name: 'r', kind: 'token', scopes: ['read'], admin: false, hide_unavailable: true }
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/notifications')
  const w = mount(NotificationsView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { w, sent }
}

describe('NotificationsView', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists them newest first; marks and clears the selected ones, or all', async () => {
    const { w, sent } = await render()
    const rows = w.findAll('[data-test=notification]')
    expect(rows.map((r) => r.text())).toEqual([expect.stringContaining('Berserk: not found'), expect.stringContaining('Berserk: 2 new chapters')])
    expect(rows[0]!.classes()).toContain('fw-semibold')
    expect(rows[1]!.text()).toContain('server')

    await w.findAll('[data-test=select-notification]')[0]!.setValue(true)
    await w.find('[data-test=mark-selected-read]').trigger('click')
    await flushPromises()
    await w.find('[data-test=select-all]').setValue(true)
    await w.find('[data-test=clear-selected]').trigger('click')
    await flushPromises()
    await w.find('[data-test=clear-all]').trigger('click')
    await flushPromises()
    expect(sent.map((s) => [s.url.replace('http://localhost/api', ''), s.body])).toEqual([
      ['/v1/notifications/mark', { ids: [2], read: true }],
      ['/v1/notifications/clear', { ids: [2, 1] }],
      ['/v1/notifications/clear', { all: true }]
    ])
  })
})
