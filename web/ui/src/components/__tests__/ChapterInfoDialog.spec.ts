import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub, config } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const details = {
  download: {
    path: '/lib/B/1.cbz',
    provider: 'p',
    manga_id: 'm',
    manga_title: 'B',
    volume: 0,
    chapter: 1,
    chapter_title: 'One',
    format: 'CBZ',
    pages: 3,
    downloaded: '2026-12-01T10:00:00Z'
  },
  info: {
    size: 3000000,
    mtime: 1,
    pages: 3,
    image_formats: { jpeg: 2, png: 1 },
    width: 800,
    height: 1200,
    min_width: 800,
    max_width: 1600,
    min_height: 1200,
    max_height: 1200,
    spreads: 1,
    read: '2026-12-13T10:00:00Z'
  },
  versions: [
    {
      id: 2,
      download: '/lib/B/1.cbz',
      kind: 'repack',
      steps: ['split spreads'],
      source: 1,
      format: 'CBZ',
      size: 2000000,
      pages: 4,
      created: '2026-12-13T10:00:00Z',
      active: true
    },
    {
      id: 1,
      download: '/lib/B/1.cbz',
      kind: 'original',
      provider: 'p',
      manga_title: 'B',
      file: '1-ab.cbz',
      format: 'CBZ',
      size: 3000000,
      pages: 3,
      created: '2026-12-01T10:00:00Z'
    },
    {
      id: 3,
      download: '/lib/B/1.cbz',
      kind: 'provider',
      provider: 'q',
      manga_id: 'bc',
      manga_title: 'B (Official Colored)',
      chapter_title: 'One (colored)',
      chapter: 1,
      chapter_url: 'https://q/c/1',
      file: '1-cd.cbz',
      format: 'CBZ',
      size: 4000000,
      pages: 5,
      created: '2026-12-14T10:00:00Z',
      info: {
        size: 4000000,
        mtime: 2,
        pages: 5,
        image_formats: { png: 5 },
        read: '2026-12-14T10:00:00Z'
      }
    }
  ]
}

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub })

describe('ChapterInfoDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('shows the file, its pages and its versions', async () => {
    setActivePinia(createPinia())
    const calls: string[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      calls.push(`${input.method} ${new URL(input.url).pathname}${new URL(input.url).search}`)
      return input.url.includes('/chapter-info') ? Response.json(details) : Response.json([])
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
    const { default: ChapterInfoDialog } = await import('../ChapterInfoDialog.vue')
    const w = mount(ChapterInfoDialog, {
      props: { open: true, manga: 7, path: '/lib/B/1.cbz', title: '1' }
    })
    await flushPromises()
    expect(calls).toContain('GET /api/v1/library/mangas/7/chapter-info?path=%2Flib%2FB%2F1.cbz')
    expect(w.find('[data-test=info-pages]').text()).toBe('3 (jpeg 2, png 1)')
    expect(w.text()).toContain('mostly 800×1200 (width 800–1600, height 1200)')
    // the one in use: a repack, its source the original
    expect(w.find('[data-test=info-steps]').text()).toBe('split spreads')
    expect(w.find('[data-test=info-save-original]').attributes('href')).toContain('version=1')
    // as a version row says it: the provider as a badge, the title, no "From p:" text
    expect(w.find('[data-test=info-source] [data-test=version-label-provider]').text()).toBe('p')
    expect(w.find('[data-test=info-source] [data-test=version-title]').text()).toBe('B')
    expect(w.find('[data-test=version-in-use]').exists()).toBe(true)
    expect(w.find('[data-test=info-others] [data-test=version-label-provider]').text()).toBe('p')
    expect(w.find('[data-test=info-others]').text()).not.toContain('from p')
  })

  // the bug: processed as it downloaded, its original not kept: no provider nor titles
  it("a processed chapter without its original: the download's origin, the original again", async () => {
    setActivePinia(createPinia())
    const repack = { ...details.versions[0]!, source: undefined }
    vi.stubGlobal('fetch', async (input: Request | string) =>
      String(typeof input === 'string' ? input : input.url).includes('/chapter-info')
        ? Response.json({ ...details, versions: [repack] })
        : Response.json([{ id: 'p', name: 'Pee' }])
    )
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
    const { default: ChapterInfoDialog } = await import('../ChapterInfoDialog.vue')
    const w = mount(ChapterInfoDialog, {
      props: { open: true, manga: 7, path: '/lib/B/1.cbz', title: '1', canFetch: true }
    })
    await flushPromises()
    expect(w.find('[data-test=info-provider]').text()).toBe('Pee')
    expect(w.find('[data-test=info-origin-chapter]').text()).toBe('1 · One')
    expect(w.find('[data-test=version-kind]').text()).toBe('processed')
    expect(w.find('[data-test=version-in-use]').exists()).toBe(false)
    await w.find('[data-test=info-get-original]').trigger('click')
    expect(w.emitted('original')?.[0]).toEqual([{ provider: 'p', manga_id: 'm' }])
  })

  it('shows another version: its file, its origin and how it differs', async () => {
    setActivePinia(createPinia())
    vi.stubGlobal('fetch', async (input: Request) =>
      input.url.includes('/chapter-info') ? Response.json(details) : Response.json([])
    )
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
    const { default: ChapterInfoDialog } = await import('../ChapterInfoDialog.vue')
    const w = mount(ChapterInfoDialog, {
      props: { open: true, manga: 7, path: '/lib/B/1.cbz', title: '1', version: 3, mangaTitle: 'B' }
    })
    await flushPromises()
    expect(w.find('[data-test=info-path]').text()).toBe('/lib/B/.versions/1-cd.cbz')
    expect(w.find('[data-test=info-provider]').text()).toContain('q')
    expect(w.find('[data-test=info-origin-manga]').text()).toContain('B (Official Colored)')
    // its own manga there, not one the chapter's record links
    expect(w.find('[data-test=info-manga-page]').exists()).toBe(true)
    expect(w.find('[data-test=info-link]').exists()).toBe(false)
    expect(w.find('[data-test=info-origin-manga] strong').text()).toBe('(Official Colored)')
    expect(w.find('[data-test=info-origin-chapter]').text()).toBe('1 · One (colored)')
    expect(w.find('[data-test=external-link]').attributes('href')).toBe('https://q/c/1')
    expect(w.find('[data-test=info-pages]').text()).toBe('5 (png 5)')
    expect(w.find('[data-test=info-diff]').text()).toContain('pages: 4 → 5 (+1)')
    await w.find('[data-test=info-compare]').trigger('click')
    expect(w.emitted('compare')?.[0]?.map((v) => (v as { id: number }).id)).toEqual([3, 2])
  })

  // the bug: a MangaSee chapter's page opened a site that's gone, and nothing linked it
  it("a chapter of its provider's old site: no dead link, linked from here", async () => {
    setActivePinia(createPinia())
    const download = {
      ...details.download,
      manga_id: '',
      chapter_url: 'https://old/c/1',
      old_site: 'Old',
      unlinked: true
    }
    vi.stubGlobal('fetch', async (input: Request | string) =>
      String(typeof input === 'string' ? input : input.url).includes('/chapter-info')
        ? Response.json({ ...details, download, versions: [] })
        : Response.json([{ id: 'p', name: 'Pee' }])
    )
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
    const { default: ChapterInfoDialog } = await import('../ChapterInfoDialog.vue')
    const w = mount(ChapterInfoDialog, {
      props: { open: true, manga: 7, path: '/lib/B/1.cbz', title: '1', canLink: true }
    })
    await flushPromises()
    expect(w.find('[data-test=external-link]').exists()).toBe(false)
    expect(w.find('[data-test=info-old-site]').text()).toBe('downloaded from Old')
    expect(w.find('[data-test=info-manga-page]').exists()).toBe(false)
    await w.find('[data-test=info-link]').trigger('click')
    expect(w.emitted('link')).toHaveLength(1)
  })
})
