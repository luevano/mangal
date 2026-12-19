import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('VersionFetchDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('plans the selected chapters from the picked provider, then starts the job', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    const plan = { provider: 'mango-mangadex', manga_id: 'md', manga_title: 'Berserk', from: 'mango-mangapill', from_manga_title: 'Berserk', folder: '/lib/Berserk', found: [{ number: 3, title: 'Three' }], not_found: [], downloaded: [], lines: ['get chapter 3 from mango-mangapill ("Three") as a version'] }
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET' && input.url.includes('/search')) return Response.json([])
      if (input.method === 'GET') return Response.json([{ id: 'mango-mangadex', name: 'MangaDex' }, { id: 'mango-mangapill', name: 'Mangapill' }])
      posted.push({ url: input.url, body: await input.json() })
      return Response.json({ ...plan, ...(input.url.includes('apply=true') ? { job: { id: 4, title: 'Berserk: chapter 3 from Mangapill, as versions' } } : {}) })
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
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, { props: { open: true, manga: 7, title: 'Berserk', provider: 'mango-mangadex', paths: ['/lib/Berserk/3.cbz'] } })
    await flushPromises()
    expect(w.text()).toContain('This chapter')
    await w.find('[data-test=version-fetch-from]').setValue('mango-mangapill')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]!.url).toContain('/v1/library/mangas/7/versions/fetch')
    expect(posted[0]!.body).toEqual({ from: 'mango-mangapill', chapters: ['/lib/Berserk/3.cbz'] })
    const { usePlan } = await import('@/stores/plan')
    const p = usePlan()
    expect(p.plan?.summary).toBe('1 chapters from Mangapill "Berserk", as versions')
    await p.apply()
    expect(posted[1]!.url).toContain('apply=true')
    expect(p.result?.result?.summary).toBe('Queued: Berserk: chapter 3 from Mangapill, as versions')
  })

  it('without chapters offers the fill and making it the source, which plans a source-only move', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    // the move goes through change(): fetch(url, init), not a Request
    vi.stubGlobal('fetch', async (req: Request | string, init?: RequestInit) => {
      const input = typeof req === 'string' ? new Request(`http://localhost${req}`, init) : req
      if (input.method === 'GET' && input.url.includes('/search')) return Response.json([])
      if (input.method === 'GET') return Response.json([{ id: 'mango-mangadex', name: 'MangaDex' }, { id: 'mango-mangapill', name: 'Mangapill' }])
      posted.push({ url: input.url, body: await input.json() })
      return Response.json({ applied: false, plan: { kind: 'move', lines: ['x'], hash: 'h' } })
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
    useStatus().me = { name: 'ana', kind: 'user', scopes: ['read', 'manage', 'download'], admin: false, hide_unavailable: true }
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, { props: { open: true, manga: 7, title: 'Berserk', provider: 'mango-mangadex', sourceMangaId: 'md', paths: [], chapters: 3 } })
    await flushPromises()
    expect(w.find('[data-test=fetch-mode-versions]').exists()).toBe(true)
    expect(w.find('[data-test=fetch-mode-fill]').exists()).toBe(true)
    await w.find('[data-test=fetch-mode-source]').setValue(true)
    await w.find('[data-test=version-fetch-from]').setValue('mango-mangapill')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]!.url).toContain('/v1/library/move')
    expect(posted[0]!.body).toMatchObject({ manga: 7, provider: 'mango-mangapill', full: false, query: 'Berserk' })
  })

  it('fetches as another format with the manga\'s processing, a profile needing a missing upscaler blocks with its setup', async () => {
    setActivePinia(createPinia())
    const posted: unknown[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      const u = input.url
      if (input.method === 'GET' && u.includes('/search')) return Response.json([])
      if (u.endsWith('/v1/config')) return Response.json([{ key: 'download.format', value: 'CBZ' }])
      if (u.includes('/processing/profiles')) return Response.json([{ id: 3, name: 'Big', global: true, processing: { upscale: { tool: 'waifu2x', scale: 4 } }, created: '', updated: '' }])
      if (u.endsWith('/library/processing')) return Response.json({ default: { webp: true }, upscalers: [{ tool: 'waifu2x', key: 'tools.waifu2x.path', ready: false }] })
      if (u.endsWith('/versions')) return Response.json({ manga: 7, versions: [], keep_original_default: false, effective: { split: true } })
      if (u.includes('/chapter-info')) return Response.json({ download: {}, info: { pages: 20, width: 1000, height: 1500 } })
      if (input.method === 'GET') return Response.json([{ id: 'mango-mangadex', name: 'MangaDex' }, { id: 'mango-mangapill', name: 'Mangapill' }])
      posted.push(await input.json())
      return Response.json({ provider: 'p', manga_id: 'm', manga_title: 'B', folder: '/f', found: [], not_found: [], downloaded: [], lines: [], format: 'ZIP' })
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
    useStatus().me = { name: 'ana', kind: 'user', scopes: ['read', 'manage', 'admin'], admin: true, hide_unavailable: true }
    const { default: VersionFetchDialog } = await import('../VersionFetchDialog.vue')
    const w = mount(VersionFetchDialog, { props: { open: true, manga: 7, title: 'Berserk', provider: 'mango-mangadex', paths: ['/lib/Berserk/3.cbz'] }, global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } } })
    await flushPromises()
    expect(w.find('[data-test=fetch-format]').text()).toContain('CBZ (download.format)')
    expect(w.findAll('[data-test=processing-step]').map((b) => b.text())).toEqual(['split'])
    await w.find('[data-test=version-fetch-from]').setValue('mango-mangapill')
    await w.find('[data-test=fetch-format]').setValue('ZIP')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]).toEqual({ from: 'mango-mangapill', chapters: ['/lib/Berserk/3.cbz'], format: 'ZIP', processing: { split: true } })

    await w.setProps({ open: false })
    await w.setProps({ open: true })
    await flushPromises()
    await w.find('[data-test=processing-pick]').setValue('profile:3')
    expect(w.find('[data-test=profile-global]').exists()).toBe(true)
    expect(w.find('[data-test=processing-missing]').text()).toContain('waifu2x-ncnn-vulkan')
    expect(w.find('[data-test=processing-missing]').text()).toContain('Set up')
    // 20 pages of 1000×1500 at 4×, as PNG
    expect(w.find('[data-test=processing-memory]').attributes('title')).toContain('About 1.4 GB')
    expect((w.find('[type=submit]').element as HTMLButtonElement).disabled).toBe(true)
  })

  it("shows the plan's format and processing steps, and the PDF note", async () => {
    const { default: FetchPlan } = await import('../plan/FetchPlan.vue')
    const detail = { provider: 'p', manga_id: 'm', manga_title: 'B', folder: '/f', found: [], not_found: [], downloaded: [], lines: [], format: 'CBZ', processing: { webp: true, format: 'PDF' }, processing_profile: 'Small', no_pages: true }
    const w = mount(FetchPlan, { props: { detail, versions: true }, global: { stubs: { ProviderName: true } } })
    expect(w.findAll('[data-test=fetch-step]').map((b) => b.text())).toEqual(['WebP 90', 'PDF'])
    expect(w.text()).toContain('Small')
    expect(w.find('[data-test=fetch-pdf-note]').exists()).toBe(true)
  })
})
