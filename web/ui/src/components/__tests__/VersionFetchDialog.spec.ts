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
})
