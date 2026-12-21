import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('TrackingPanel', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('turns a tracker on with only what changed, and off', async () => {
    setActivePinia(createPinia())
    const sent: { method: string; url: string; body?: unknown }[] = []
    let tracking = [
      {
        tracker: 'anilist',
        name: 'AniList',
        enabled: true,
        account: 'david',
        id: '30002',
        tracked: true,
        started: '2026-01-02',
        progress: 10,
        suggestion: 12
      },
      {
        tracker: 'kitsu',
        name: 'Kitsu',
        enabled: true,
        id: '7',
        tracked: false,
        progress: 0,
        suggestion: 12
      },
      {
        tracker: 'myanimelist',
        name: 'MyAnimeList',
        enabled: true,
        tracked: false,
        progress: 0,
        suggestion: 12
      }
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
          super(
            typeof input === 'string' && input.startsWith('/') ? `http://localhost${input}` : input,
            init
          )
        }
      }
    )
    vi.resetModules()
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, {
      global: { stubs: { RouterLink: RouterLinkStub } },
      props: { manga: 4 }
    })
    await flushPromises()
    // no id: it can't be turned on
    expect((w.find('#track-myanimelist').element as HTMLInputElement).disabled).toBe(true)
    // no id: linking it is the badges' (the page binds it)
    await w.find('[data-test=tracking-myanimelist] [data-test=tracking-link]').trigger('click')
    expect(w.emitted('link')?.[0]).toEqual(['mal'])
    // Kitsu on as shown (the suggestion): nothing set exactly
    await w.find('#track-kitsu').setValue(true)
    expect((w.find('#read-kitsu').element as HTMLInputElement).value).toBe('12')
    await w.find('[data-test=tracking-kitsu] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[0]).toEqual({
      method: 'PUT',
      url: expect.stringContaining('/v1/library/mangas/4/tracking/kitsu'),
      body: {}
    })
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
    expect(sent[2]).toEqual({
      method: 'DELETE',
      url: expect.stringContaining('/v1/library/mangas/4/tracking/anilist')
    })
  })

  it("a provider's manga: pending, what the trackers have on demand, send now", async () => {
    setActivePinia(createPinia())
    const urls: string[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      urls.push(`${input.method} ${input.url}`)
      if (input.method === 'POST') return Response.json({ sent: 1, pending: 0 })
      const remote = input.url.includes('remote=true')
      return Response.json([
        {
          tracker: 'anilist',
          name: 'AniList',
          enabled: true,
          account: 'david',
          id: '19',
          tracked: true,
          progress: 3,
          suggestion: 3,
          pending: true,
          ...(remote
            ? { remote: { found: true, progress: 5, started: '2025-01-02', status: 'CURRENT' } }
            : {})
        },
        {
          tracker: 'kitsu',
          name: 'Kitsu',
          enabled: true,
          tracked: false,
          progress: 0,
          suggestion: 3
        },
        {
          tracker: 'myanimelist',
          name: 'MyAnimeList',
          enabled: true,
          tracked: false,
          progress: 0,
          suggestion: 3
        }
      ])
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
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, {
      global: { stubs: { RouterLink: RouterLinkStub } },
      props: { provider: 'mango-x', mangaId: 'm 1' }
    })
    await flushPromises()
    expect(urls[0]).toBe('GET http://localhost/api/v1/providers/mango-x/tracking?manga_id=m%201')
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-pending]').exists()).toBe(true)
    expect(w.find('[data-test=tracking-kitsu] [data-test=tracking-link]').exists()).toBe(true)
    expect(w.find('[data-test=tracking-there]').exists()).toBe(false)
    await w.find('[data-test=tracking-remote]').trigger('click')
    await flushPromises()
    expect(urls[1]).toContain('remote=true')
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-there]').text()).toBe(
      'There: 5 read since 2025-01-02 (current)'
    )
    await w.find('[data-test=tracking-sync]').trigger('click')
    await flushPromises()
    expect(urls[2]).toBe(
      'POST http://localhost/api/v1/providers/mango-x/tracking/sync?manga_id=m%201'
    )
  })

  it('a tracker ahead of the read history: mark the chapters up to it read, not sent back', async () => {
    setActivePinia(createPinia())
    const posts: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'POST') {
        posts.push({ url: input.url, body: await input.json() })
        return Response.json({ chapters: 14, changed: 2, synced: [] })
      }
      return Response.json([
        {
          tracker: 'anilist',
          name: 'AniList',
          enabled: true,
          account: 'david',
          id: '19',
          tracked: true,
          progress: 12,
          suggestion: 12,
          remote: { found: true, progress: 14 }
        }
      ])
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
    useStatus().me = {
      name: 'david',
      kind: 'user',
      scopes: ['read', 'progress'],
      admin: false,
      hide_unavailable: true
    }
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, {
      global: { stubs: { RouterLink: RouterLinkStub } },
      props: { manga: 4 }
    })
    await flushPromises()
    const button = w.find('[data-test=tracking-mark-ahead]')
    expect(button.text()).toBe('Mark 1–14 read')
    await button.trigger('click')
    await flushPromises()
    expect(posts).toEqual([
      {
        url: 'http://localhost/api/v1/history/mark',
        body: { library_manga: 4, chapters: '-14', unread: false, sync: false }
      }
    ])
    expect(w.emitted('marked')).toHaveLength(1)
  })

  it("your own id: picked from the search, or typed without browse; back to the manga's", async () => {
    setActivePinia(createPinia())
    const puts: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'PUT') {
        puts.push({ url: input.url, body: await input.json() })
        return Response.json({
          tracker: 'myanimelist',
          name: 'MyAnimeList',
          enabled: true,
          own_id: '55',
          tracked: true,
          progress: 3,
          suggestion: 3,
          synced: true
        })
      }
      if (input.url.includes('/v1/metadata/sources'))
        return Response.json([{ code: 'mal', name: 'MyAnimeList', enabled: true }])
      if (input.url.includes('/search'))
        return Response.json([
          { id: '55', title: 'Berserk', url: 'https://myanimelist.net/manga/55', score: 1 }
        ])
      return Response.json([
        {
          tracker: 'anilist',
          name: 'AniList',
          enabled: true,
          id: '19',
          own_id: '20',
          tracked: true,
          progress: 3,
          suggestion: 3
        },
        {
          tracker: 'myanimelist',
          name: 'MyAnimeList',
          enabled: false,
          tracked: false,
          progress: 0,
          suggestion: 3
        }
      ])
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
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'progress', 'browse'],
      admin: false,
      hide_unavailable: true
    }
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, {
      global: { stubs: { RouterLink: RouterLinkStub } },
      props: { manga: 4, title: 'Berserk' }
    })
    await flushPromises()
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-own-id]').text()).toBe(
      'your id 20'
    )
    expect(
      w.find('[data-test=tracking-myanimelist] [data-test=tracking-off]').attributes('title')
    ).toContain('read.history.myanimelist')
    // MyAnimeList has no id: picked from its search
    expect((w.find('#track-myanimelist').element as HTMLInputElement).disabled).toBe(true)
    await w.find('[data-test=tracking-menu-myanimelist]').trigger('click')
    await w.find('[data-test=tracking-myanimelist] [data-test=tracking-pick-id]').trigger('click')
    await flushPromises()
    await w.find('[data-test=metadata-pick]').trigger('click')
    await flushPromises()
    expect(puts[0]).toEqual({
      url: 'http://localhost/api/v1/library/mangas/4/tracking/myanimelist',
      body: { id: '55' }
    })
    // AniList back to the manga's
    await w.find('[data-test=tracking-menu-anilist]').trigger('click')
    await w.find('[data-test=tracking-anilist] [data-test=tracking-manga-id]').trigger('click')
    await flushPromises()
    expect(puts[1]).toEqual({
      url: 'http://localhost/api/v1/library/mangas/4/tracking/anilist',
      body: { id: '' }
    })
    // without browse the id is typed
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'progress'],
      admin: false,
      hide_unavailable: true
    }
    vi.stubGlobal('prompt', () => ' 77 ')
    await w.find('[data-test=tracking-menu-anilist]').trigger('click')
    await w.find('[data-test=tracking-anilist] [data-test=tracking-pick-id]').trigger('click')
    await flushPromises()
    expect(puts[2]!.body).toEqual({ id: '77' })
  })

  it('status, score in your format, dates cleared, private; removed there too', async () => {
    setActivePinia(createPinia())
    const sent: { method: string; url: string; body?: unknown }[] = []
    const scores = [
      { raw: 0, label: '-' },
      ...[1, 2, 3, 4, 5].map((n) => ({ raw: n * 20 - 10, label: `${n} ★` }))
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET')
        return Response.json([
          {
            tracker: 'anilist',
            name: 'AniList',
            enabled: true,
            account: 'david',
            id: '19',
            tracked: true,
            progress: 3,
            suggestion: 3,
            started: '2026-01-02',
            finished: '2026-02-03',
            status: 'reading',
            score: 52,
            score_label: '3 ★',
            private: false,
            statuses: ['reading', 'completed', 'on_hold', 'dropped', 'plan_to_read', 'rereading'],
            score_format: 'anilist/POINT_5',
            scores,
            has_private: true
          },
          {
            tracker: 'myanimelist',
            name: 'MyAnimeList',
            enabled: true,
            account: 'david',
            id: '2',
            tracked: true,
            progress: 3,
            suggestion: 3,
            score: 0,
            score_label: '-',
            statuses: ['reading'],
            score_format: 'myanimelist',
            scores: [{ raw: 0, label: '-' }]
          }
        ])
      if (input.method === 'DELETE') {
        sent.push({ method: 'DELETE', url: input.url })
        return new Response(null, { status: 204 })
      }
      sent.push({ method: input.method, url: input.url, body: await input.json() })
      return Response.json({ tracker: 'anilist', name: 'AniList', progress: 3, synced: true })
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
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, {
      global: { stubs: { RouterLink: RouterLinkStub } },
      props: { manga: 4 }
    })
    await flushPromises()
    // 52 shows as its choice (3 stars); MyAnimeList has no private
    expect((w.find('#score-anilist').element as HTMLSelectElement).value).toBe('50')
    expect(w.find('#private-myanimelist').exists()).toBe(false)
    expect(w.find('[data-test=tracking-anilist] [data-test=tracking-save]').exists()).toBe(false)
    await w.find('#status-anilist').setValue('rereading')
    await w.find('#score-anilist').setValue(90)
    await w
      .find('[data-test=tracking-anilist] [data-test=tracking-clear-finished]')
      .trigger('click')
    await w.find('#private-anilist').setValue(true)
    await w.find('[data-test=tracking-anilist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[0]!.body).toEqual({ status: 'rereading', score: 90, finished: '', private: true })
    // off, removed there too
    await w.find('#track-myanimelist').setValue(false)
    await w
      .find('[data-test=tracking-myanimelist] [data-test=tracking-remove-there]')
      .setValue(true)
    await w.find('[data-test=tracking-myanimelist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[1]).toEqual({
      method: 'DELETE',
      url: 'http://localhost/api/v1/library/mangas/4/tracking/myanimelist?on_tracker=true'
    })
  })
})
