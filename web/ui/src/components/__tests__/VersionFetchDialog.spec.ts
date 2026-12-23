import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub, config } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub })

describe('VersionFetchDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('plans the selected chapters from the picked provider, then starts the job', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    const plan = {
      provider: 'mango-mangadex',
      manga_id: 'md',
      manga_title: 'Berserk',
      from: 'mango-mangapill',
      from_manga_title: 'Berserk',
      folder: '/lib/Berserk',
      found: [{ number: 3, title: 'Three' }],
      not_found: [],
      downloaded: [],
      lines: ['get chapter 3 from mango-mangapill ("Three") as a version']
    }
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET' && input.url.includes('/search'))
        return Response.json([{ id: 'mp', title: 'Berserk' }])
      if (input.method === 'GET')
        return Response.json([
          { id: 'mango-mangadex', name: 'MangaDex' },
          { id: 'mango-mangapill', name: 'Mangapill' }
        ])
      // the search it records isn't what's asked here
      if (input.url.includes('/me/searches/')) return new Response(null, { status: 204 })
      posted.push({ url: input.url, body: await input.json() })
      return Response.json({
        ...plan,
        ...(input.url.includes('apply=true')
          ? { job: { id: 4, title: 'Berserk: chapter 3 from Mangapill, as versions' } }
          : {})
      })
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
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, {
      props: {
        open: true,
        manga: 7,
        title: 'Berserk',
        provider: 'mango-mangadex',
        paths: ['/lib/Berserk/3.cbz']
      }
    })
    await flushPromises()
    expect(w.text()).toContain('This chapter')
    await w.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    await w.find('[data-test=multi-result]').trigger('click')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]!.url).toContain('/v1/library/mangas/7/versions/fetch')
    expect(posted[0]!.body).toEqual({
      from: 'mango-mangapill',
      from_manga_id: 'mp',
      chapters: ['/lib/Berserk/3.cbz']
    })
    const { usePlan } = await import('@/stores/plan')
    const p = usePlan()
    await p.apply()
    expect(posted[1]!.url).toContain('apply=true')
    expect(p.result?.result?.summary).toBe('Queued: Berserk: chapter 3 from Mangapill, as versions')
  })

  it("a processed chapter's original again: from its own provider, not processed, as the parent closes it", async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    const plan = {
      provider: 'mango-mangadex',
      manga_id: 'md',
      manga_title: 'Berserk',
      from: 'mango-mangapill',
      from_manga_title: 'Berserk',
      folder: '/lib/Berserk',
      found: [{ number: 3, title: 'Three' }],
      not_found: [],
      downloaded: [],
      lines: ['get chapter 3 from mango-mangapill ("Three") as a version']
    }
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET' && input.url.includes('/search'))
        return Response.json([{ id: 'mp', title: 'Berserk' }])
      if (input.method === 'GET')
        return Response.json([
          { id: 'mango-mangadex', name: 'MangaDex' },
          { id: 'mango-mangapill', name: 'Mangapill' }
        ])
      // the search it records isn't what's asked here
      if (input.url.includes('/me/searches/')) return new Response(null, { status: 204 })
      posted.push({ url: input.url, body: await input.json() })
      return Response.json({
        ...plan,
        ...(input.url.includes('apply=true')
          ? { job: { id: 4, title: 'Berserk: chapter 3 from Mangapill, as versions' } }
          : {})
      })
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
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, {
      props: {
        open: false,
        manga: 7,
        title: 'Berserk',
        provider: 'mango-mangadex',
        paths: ['/lib/Berserk/3.cbz'],
        original: { provider: 'mango-mangadex', manga_id: 'md' }
      }
    })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.find('#vf-pick').exists()).toBe(false)
    await w.find('form').trigger('submit')
    // the bug: closing it cleared the provider before the plan was asked for
    await w.setProps({ open: false })
    await flushPromises()
    const { usePlan } = await import('@/stores/plan')
    await usePlan().apply()
    for (const p of posted)
      expect(p.body).toEqual({
        from: 'mango-mangadex',
        from_manga_id: 'md',
        chapters: ['/lib/Berserk/3.cbz']
      })
    expect(posted.length).toBe(2)
  })

  it('without chapters offers the fill and Change provider, which plans the move with the settings deciding', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    // the move goes through change(): fetch(url, init), not a Request
    vi.stubGlobal('fetch', async (req: Request | string, init?: RequestInit) => {
      const input = typeof req === 'string' ? new Request(`http://localhost${req}`, init) : req
      if (input.method === 'GET' && input.url.includes('/search'))
        return Response.json([{ id: 'mp', title: 'Berserk' }])
      if (input.method === 'GET')
        return Response.json([
          { id: 'mango-mangadex', name: 'MangaDex' },
          { id: 'mango-mangapill', name: 'Mangapill' }
        ])
      // the search it records isn't what's asked here
      if (input.url.includes('/me/searches/')) return new Response(null, { status: 204 })
      posted.push({ url: input.url, body: await input.json() })
      return Response.json({ applied: false, plan: { kind: 'move', lines: ['x'], hash: 'h' } })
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
      scopes: ['read', 'manage', 'download'],
      admin: false,
      hide_unavailable: true
    }
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, {
      props: {
        open: true,
        manga: 7,
        title: 'Berserk',
        provider: 'mango-mangadex',
        sourceMangaId: 'md',
        paths: [],
        chapters: 3
      }
    })
    await flushPromises()
    expect(w.find('[data-test=fetch-mode-versions]').exists()).toBe(true)
    expect(w.find('[data-test=fetch-mode-fill]').exists()).toBe(true)
    await w.find('[data-test=fetch-mode-source]').setValue(true)
    await w.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    await w.find('[data-test=multi-result]').trigger('click')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]!.url).toContain('/v1/library/move')
    expect(posted[0]!.body).toEqual({ manga: 7, provider: 'mango-mangapill', manga_id: 'mp' })

    await w.find('[data-test=fetch-mode-fill]').setValue(true)
    await w.find('[data-test=fetch-chapters]').setValue('1-2')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[1]!.url).toContain('/v1/providers/mango-mangadex/fill')
    expect(posted[1]!.body).toEqual({
      manga_id: 'md',
      from: 'mango-mangapill',
      from_manga_id: 'mp',
      chapters: '1-2'
    })
  })

  it("fetches as another format with the manga's processing, a profile needing a missing upscaler blocks with its setup", async () => {
    setActivePinia(createPinia())
    const posted: unknown[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      const u = input.url
      if (input.method === 'GET' && u.includes('/search'))
        return Response.json([{ id: 'mp', title: 'Berserk' }])
      if (u.endsWith('/v1/config')) return Response.json([{ key: 'download.format', value: 'CBZ' }])
      if (u.includes('/processing/profiles'))
        return Response.json([
          {
            id: 3,
            name: 'Big',
            global: true,
            processing: { upscale: { tool: 'waifu2x', scale: 4 } },
            created: '',
            updated: ''
          }
        ])
      if (u.endsWith('/library/processing'))
        return Response.json({
          default: { webp: true },
          upscalers: [{ tool: 'waifu2x', key: 'tools.waifu2x.path', ready: false }]
        })
      if (u.endsWith('/versions'))
        return Response.json({
          manga: 7,
          versions: [],
          keep_original_default: false,
          effective: { split: true }
        })
      if (u.endsWith('/processing/memory')) {
        const b = await input.json()
        return Response.json(
          b.processing?.profile
            ? { bytes: 1.4e9, streamed: 30e6, limit: 'auto', available: 2e9, stream: true }
            : { bytes: 50e6, streamed: 5e6, limit: 'auto' }
        )
      }
      if (input.method === 'GET')
        return Response.json([
          { id: 'mango-mangadex', name: 'MangaDex' },
          { id: 'mango-mangapill', name: 'Mangapill' }
        ])
      // the search it records isn't what's asked here
      if (input.url.includes('/me/searches/')) return new Response(null, { status: 204 })
      posted.push(await input.json())
      return Response.json({
        provider: 'p',
        manga_id: 'm',
        manga_title: 'B',
        folder: '/f',
        found: [],
        not_found: [],
        downloaded: [],
        lines: [],
        format: 'ZIP'
      })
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
      scopes: ['read', 'manage', 'admin'],
      admin: true,
      hide_unavailable: true
    }
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, {
      props: {
        open: true,
        manga: 7,
        title: 'Berserk',
        provider: 'mango-mangadex',
        paths: ['/lib/Berserk/3.cbz']
      },
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
    })
    await flushPromises()
    expect(w.find('[data-test=fetch-format]').text()).toContain('CBZ · default')
    expect(w.findAll('[data-test=processing-step]').map((b) => b.text())).toEqual(['split'])
    await w.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    await w.find('[data-test=multi-result]').trigger('click')
    await w.find('[data-test=fetch-format]').setValue('ZIP')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]).toEqual({
      from: 'mango-mangapill',
      from_manga_id: 'mp',
      chapters: ['/lib/Berserk/3.cbz'],
      format: 'ZIP',
      processing: { split: true },
      preview: true
    })

    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    await w.find('[data-test=processing-pick]').setValue('profile:3')
    expect(w.find('[data-test=profile-global]').exists()).toBe(true)
    expect(w.find('[data-test=processing-missing]').text()).toContain('waifu2x-ncnn-vulkan')
    expect(w.find('[data-test=processing-missing]').text()).toContain('Set up')
    // the server's estimate: too big to hold, so no preview
    await flushPromises()
    expect(w.find('[data-test=processing-memory]').attributes('title')).toContain(
      'about 1.4 GB held'
    )
    expect((w.find('[data-test=fetch-preview]').element as HTMLInputElement).disabled).toBe(true)
    expect((w.find('[type=submit]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it("shows the plan's format and processing steps, and the PDF note", async () => {
    const { default: FetchPlan } = await import('../plan/FetchPlan.vue')
    const detail = {
      provider: 'p',
      manga_id: 'm',
      manga_title: 'B',
      folder: '/f',
      found: [],
      not_found: [],
      downloaded: [],
      lines: [],
      format: 'CBZ',
      processing: { webp: true, format: 'PDF' },
      processing_profile: 'Small',
      no_pages: true
    }
    const w = mount(FetchPlan, {
      props: { detail, versions: true },
      global: { stubs: { ProviderName: true } }
    })
    expect(w.findAll('[data-test=fetch-step]').map((b) => b.text())).toEqual(['WebP 90', 'PDF'])
    expect(w.text()).toContain('Small')
    expect(w.find('[data-test=fetch-pdf-note]').exists()).toBe(true)
  })

  it("shows the plan's memory: in memory, streamed, or blocked with the setting to change", async () => {
    setActivePinia(createPinia())
    const { useStatus } = await import('@/stores/status')
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'manage', 'admin'],
      admin: true,
      hide_unavailable: true
    }
    const { default: FetchPlan } = await import('../plan/FetchPlan.vue')
    const base = {
      provider: 'p',
      manga_id: 'm',
      manga_title: 'B',
      folder: '/f',
      found: [],
      not_found: [],
      downloaded: [],
      lines: [],
      format: 'CBZ',
      processing: { webp: true }
    }
    const stubs = {
      global: {
        stubs: { ProviderName: true, RouterLink: { template: '<a class="setting"><slot /></a>' } }
      }
    }
    let w = mount(FetchPlan, {
      props: {
        detail: { ...base, memory: { bytes: 300e6, streamed: 2e6, limit: 'auto', available: 8e9 } },
        versions: true
      },
      ...stubs
    })
    expect(w.find('[data-test=memory-mode]').text()).toBe('in memory')
    expect(w.find('[data-test=memory-line]').text()).toContain('about 300 MB')
    expect(w.find('[data-test=memory-change]').text()).toBe('Change')
    w = mount(FetchPlan, {
      props: {
        detail: {
          ...base,
          memory: { bytes: 6e9, streamed: 30e6, limit: 'auto', available: 8e9, stream: true }
        },
        versions: true
      },
      ...stubs
    })
    expect(w.find('[data-test=memory-mode]').text()).toBe('streamed: too big for memory')
    expect(w.find('[data-test=memory-line]').text()).toContain('about 30 MB')
    w = mount(FetchPlan, {
      props: {
        detail: {
          ...base,
          memory: {
            bytes: 9e9,
            streamed: 9e9,
            limit: 'never',
            available: 8e9,
            blocked: 'needs about 9 GB'
          }
        },
        versions: true
      },
      ...stubs
    })
    expect(w.find('[data-test=memory-blocked]').text()).toContain('needs about 9 GB')
    expect(w.find('[data-test=memory-change]').exists()).toBe(true)
  })
})
