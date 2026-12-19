import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { Notification } from '@/api/schemas'

const list: Notification[] = Array.from({ length: 12 }, (_, i) => ({
  id: 12 - i,
  at: '2026-12-02T10:00:00Z',
  level: i === 0 ? 'error' : 'success',
  text: `notification ${12 - i}`,
  category: i === 1 ? 'watch' : 'download',
  audience: i === 1 ? 'everyone' : 'yours',
  read: i > 2
}))

describe('notification bell', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('lists the server’s latest 10, a click marks one read, mark all read, view all', async () => {
    const sent: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'POST')
        sent.push({
          url: input.url.replace('http://localhost/api', ''),
          body: JSON.parse(await input.text())
        })
      const url = new URL(input.url)
      const out = url.pathname.endsWith('/unread')
        ? { count: 3 }
        : url.pathname.endsWith('/v1/notifications')
          ? {
              total: list.length,
              notifications: list.slice(0, Number(url.searchParams.get('limit')))
            }
          : { count: 1 }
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
    const { useStatus } = await import('../status')
    const { default: NotificationBell } = await import('@/components/NotificationBell.vue')
    const pinia = createPinia()
    setActivePinia(pinia)
    // a read-only login has its own
    useStatus().me = {
      name: 'r',
      kind: 'token',
      scopes: ['read'],
      admin: false,
      hide_unavailable: true
    }
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', component: { template: '<div/>' } },
        { path: '/n', name: 'notifications', component: { template: '<div/>' } },
        { path: '/d', name: 'downloads', component: { template: '<div/>' } },
        { path: '/w', name: 'watches', component: { template: '<div/>' } }
      ]
    })
    const w = mount(NotificationBell, { global: { plugins: [pinia, router] } })
    await w.find('[data-test=bell]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=unread]').text()).toBe('3')
    const items = w.findAll('[data-test=bell-item]')
    expect(items).toHaveLength(10)
    expect(items[0]!.text()).toContain('notification 12')
    expect(items[1]!.text()).toContain('server')
    expect(w.find('[data-test=bell-more]').text()).toBe('+ 2 more')
    // about a download: the downloads page, the › with it
    expect(items[0]!.attributes('role')).toBe('link')
    expect(items[0]!.find('.goto-chevron').exists()).toBe(true)

    await items[0]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/d')
    await w.find('[data-test=bell]').trigger('click')
    await flushPromises()
    await w.findAll('[data-test=bell-item]')[5]!.trigger('click') // read already
    await flushPromises()
    await w.find('[data-test=bell]').trigger('click')
    await flushPromises()
    await w.find('[data-test=bell-mark-all]').trigger('click')
    await flushPromises()
    expect(sent).toEqual([
      { url: '/v1/notifications/mark', body: { ids: [12], read: true } },
      { url: '/v1/notifications/mark', body: { all: true, read: true } }
    ])
    await w.find('[data-test=bell-all]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/n')
  })
})

describe('notification links', () => {
  it('goes to what it is about, its category page without one, nowhere when gone', async () => {
    vi.resetModules()
    const { useStatus } = await import('../status')
    const { notificationTo } = await import('../notifications')
    setActivePinia(createPinia())
    useStatus().me = {
      name: 'a',
      kind: 'user',
      scopes: ['read', 'manage', 'admin'],
      admin: true,
      hide_unavailable: true
    }
    const stub = { template: '<div/>' }
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        ['/library/:id', 'library-manga'],
        ['/watches/:id', 'watch'],
        ['/watches', 'watches'],
        ['/jobs/:kind', 'job-kind'],
        ['/jobs', 'jobs'],
        ['/downloads', 'downloads'],
        ['/ops', 'ops'],
        ['/health', 'health'],
        ['/providers/:provider/manga/:manga', 'provider-manga']
      ].map(([path, name]) => ({ path: path!, name: name!, component: stub }))
    })
    const base: Notification = {
      id: 1,
      at: '2026-12-18T10:00:00Z',
      level: 'info',
      text: 'x',
      category: 'watch',
      audience: 'yours',
      read: false
    }
    const to = (
      subject?: Notification['subject'],
      category: Notification['category'] = 'watch'
    ) => {
      const t = notificationTo({ ...base, category, subject })
      return t && router.resolve(t).fullPath
    }
    expect(to({ kind: 'manga', id: '7' })).toBe('/library/7')
    expect(to({ kind: 'watch', id: '3' })).toBe('/watches/3')
    expect(to({ kind: 'job', id: '5', of: 'scan' }, 'job')).toBe('/jobs/scan?job=5')
    expect(to({ kind: 'job', id: '5', of: 'repack' }, 'job')).toBe('/jobs')
    expect(to({ kind: 'op', id: '9' }, 'change')).toBe('/ops?op=9')
    expect(to({ kind: 'health', id: 'W1/watch/1' }, 'health')).toBe('/health?q=W1/watch/1')
    expect(to({ kind: 'provider-manga', id: 'berserk', of: 'p' }, 'download')).toBe(
      '/providers/p/manga/berserk'
    )
    // older ones: the category's page
    expect(to(undefined, 'download')).toBe('/downloads')
    expect(to({ kind: 'manga', id: '7', gone: true })).toBeUndefined()
    // without the page's permission: no link
    useStatus().me = {
      name: 'r',
      kind: 'token',
      scopes: ['read'],
      admin: false,
      hide_unavailable: true
    }
    expect(to({ kind: 'op', id: '9' }, 'change')).toBeUndefined()
  })
})
