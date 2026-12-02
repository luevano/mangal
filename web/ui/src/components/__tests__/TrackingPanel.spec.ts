import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('TrackingPanel', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('turns a tracker on with only what changed, and off', async () => {
    setActivePinia(createPinia())
    const sent: { method: string; url: string; body?: unknown }[] = []
    let tracking = [
      { tracker: 'anilist', name: 'AniList', enabled: true, account: 'david', id: '30002', tracked: true, started: '2026-01-02', progress: 10, suggestion: 12 },
      { tracker: 'kitsu', name: 'Kitsu', enabled: true, id: '7', tracked: false, progress: 0, suggestion: 12 },
      { tracker: 'myanimelist', name: 'MyAnimeList', enabled: true, tracked: false, progress: 0, suggestion: 12 }
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET') return Response.json(tracking)
      if (input.method === 'DELETE') {
        sent.push({ method: 'DELETE', url: input.url })
        return new Response(null, { status: 204 })
      }
      sent.push({ method: input.method, url: input.url, body: await input.json() })
      return Response.json({ ...tracking[1], tracked: true, progress: 12, synced: true })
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
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, { props: { manga: 4 } })
    await flushPromises()
    // no id: it can't be turned on
    expect((w.find('#track-myanimelist').element as HTMLInputElement).disabled).toBe(true)
    expect(w.find('[data-test=tracking-myanimelist]').text()).toContain('No id')
    // Kitsu on as shown (the suggestion): nothing set exactly
    await w.find('#track-kitsu').setValue(true)
    expect((w.find('#read-kitsu').element as HTMLInputElement).value).toBe('12')
    await w.find('[data-test=tracking-kitsu] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[0]).toEqual({ method: 'PUT', url: expect.stringContaining('/v1/library/mangas/4/tracking/kitsu'), body: {} })
    // AniList's chapters read changed: set exactly
    await w.find('#read-anilist').setValue(4)
    await w.find('[data-test=tracking-anilist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[1]!.body).toEqual({ progress: 4 })
    // off
    tracking = tracking.map((t) => ({ ...t }))
    await w.find('#track-anilist').setValue(false)
    await w.find('[data-test=tracking-anilist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[2]).toEqual({ method: 'DELETE', url: expect.stringContaining('/v1/library/mangas/4/tracking/anilist') })
  })

  it("a provider's manga: pending, what the trackers have on demand, send now", async () => {
    setActivePinia(createPinia())
    const urls: string[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      urls.push(`${input.method} ${input.url}`)
      if (input.method === 'POST') return Response.json({ sent: 1, pending: 0 })
      const remote = input.url.includes('remote=true')
      return Response.json([
        { tracker: 'anilist', name: 'AniList', enabled: true, account: 'david', id: '19', tracked: true, progress: 3, suggestion: 3, pending: true, ...(remote ? { remote: { found: true, progress: 5, started: '2025-01-02', status: 'CURRENT' } } : {}) },
        { tracker: 'kitsu', name: 'Kitsu', enabled: true, tracked: false, progress: 0, suggestion: 3 },
        { tracker: 'myanimelist', name: 'MyAnimeList', enabled: true, tracked: false, progress: 0, suggestion: 3 }
      ])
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
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, { props: { provider: 'mango-x', mangaId: 'm 1' } })
    await flushPromises()
    expect(urls[0]).toBe('GET http://localhost/api/v1/providers/mango-x/tracking?manga_id=m%201')
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-pending]').exists()).toBe(true)
    expect(w.find('[data-test=tracking-kitsu]').text()).toContain('Bind first')
    expect(w.find('[data-test=tracking-there]').exists()).toBe(false)
    await w.find('[data-test=tracking-remote]').trigger('click')
    await flushPromises()
    expect(urls[1]).toContain('remote=true')
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-there]').text()).toBe('There: 5 read since 2025-01-02 (current)')
    await w.find('[data-test=tracking-sync]').trigger('click')
    await flushPromises()
    expect(urls[2]).toBe('POST http://localhost/api/v1/providers/mango-x/tracking/sync?manga_id=m%201')
  })

  it('a tracker ahead of the read history: mark the chapters up to it read, not sent back', async () => {
    setActivePinia(createPinia())
    const posts: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      // the success toast's notification aside
      if (input.method === 'POST' && !input.url.endsWith('/v1/notifications')) {
        posts.push({ url: input.url, body: await input.json() })
        return Response.json({ chapters: 14, changed: 2, synced: [] })
      }
      return Response.json([{ tracker: 'anilist', name: 'AniList', enabled: true, account: 'david', id: '19', tracked: true, progress: 12, suggestion: 12, remote: { found: true, progress: 14 } }])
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
    const { useStatus } = await import('@/stores/status')
    useStatus().me = { name: 'david', kind: 'user', scopes: ['read', 'progress'], admin: false, hide_unavailable: true }
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, { props: { manga: 4 } })
    await flushPromises()
    const button = w.find('[data-test=tracking-mark-ahead]')
    expect(button.text()).toBe('Mark 1–14 read')
    await button.trigger('click')
    await flushPromises()
    expect(posts).toEqual([{ url: 'http://localhost/api/v1/history/mark', body: { library_manga: 4, chapters: '-14', unread: false, sync: false } }])
    expect(w.emitted('marked')).toHaveLength(1)
  })
})
