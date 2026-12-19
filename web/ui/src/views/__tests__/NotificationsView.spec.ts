import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { Notification } from '@/api/schemas'

// every confirm answered yes
vi.mock('@/stores/confirm', () => ({ useConfirm: () => ({ ask: async () => true }) }))

const list: Notification[] = [
  {
    id: 2,
    at: '2026-12-02T10:00:00Z',
    level: 'error',
    category: 'download',
    audience: 'yours',
    text: 'Berserk: not found',
    read: false,
    subject: { kind: 'provider-manga', id: 'berserk', of: 'p' }
  },
  {
    id: 1,
    at: '2026-12-01T10:00:00Z',
    level: 'success',
    category: 'watch',
    audience: 'everyone',
    text: 'Berserk: 2 new chapters',
    read: true,
    subject: { kind: 'manga', id: '7', gone: true }
  },
  {
    id: 0,
    at: '2026-11-30T10:00:00Z',
    level: 'error',
    category: 'health',
    audience: 'managers',
    text: 'W1: the provider is gone',
    read: true
  }
]

async function render() {
  const sent: { url: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    if (input.method === 'POST') sent.push({ url: input.url, body: JSON.parse(await input.text()) })
    let out: unknown = { count: 1 }
    if (input.method === 'GET' && input.url.endsWith('/v1/notifications'))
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
  const { default: NotificationsView } = await import('../NotificationsView.vue')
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
  await router.push('/notifications')
  const w = mount(NotificationsView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { w, sent }
}

describe('NotificationsView', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists them newest first; marks and clears the selected ones, or all', async () => {
    const { w, sent } = await render()
    let rows = w.findAll('[data-test=notification]')
    expect(rows.map((r) => r.text())).toEqual([
      expect.stringContaining('Berserk: not found'),
      expect.stringContaining('Berserk: 2 new chapters'),
      expect.stringContaining('W1')
    ])
    expect(rows[0]!.classes()).toContain('fw-semibold')
    expect(rows[1]!.text()).toContain('server: everyone')
    // a link to what it's about; gone: said, greyed, no link
    expect(rows[0]!.attributes('aria-label')).toBe('Berserk: not found: go to the provider page')
    expect(rows[1]!.text()).toContain('(gone)')
    expect(rows[1]!.classes()).toContain('text-secondary')
    expect(rows[1]!.attributes('role')).toBeUndefined()

    // filters: the text, a category hidden, the server's for the managers only
    // (kept in the query: the router has it a tick later)
    await w.find('[data-test=text-filter] input').setValue('berserk')
    await flushPromises()
    expect(w.findAll('[data-test=notification]')).toHaveLength(2)
    await w.find('[data-test=text-filter] input').setValue('')
    await flushPromises()
    await w.find('[data-test=filter-category]').trigger('click')
    await w.find('[data-test="filter-value-health"]').setValue(false)
    await flushPromises()
    expect(w.findAll('[data-test=notification]').map((r) => r.text())).not.toContainEqual(
      expect.stringContaining('W1')
    )
    await w.find('[data-test="filter-value-health"]').setValue(true)
    await flushPromises()
    await w.find('[data-test=filter-from]').trigger('click')
    for (const a of ['yours', 'everyone']) {
      await w.find(`[data-test="filter-value-${a}"]`).setValue(false)
      await flushPromises()
    }
    await flushPromises()
    rows = w.findAll('[data-test=notification]')
    expect(rows.map((r) => r.text())).toEqual([expect.stringContaining('W1')])
    for (const a of ['yours', 'everyone']) {
      await w.find(`[data-test="filter-value-${a}"]`).setValue(true)
      await flushPromises()
    }
    await flushPromises()
    rows = w.findAll('[data-test=notification]')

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
      ['/v1/notifications/clear', { ids: [2, 1, 0] }],
      ['/v1/notifications/clear', { all: true }]
    ])
  })
})
