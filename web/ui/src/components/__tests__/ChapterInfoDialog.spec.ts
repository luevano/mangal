import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const details = {
  download: { path: '/lib/B/1.cbz', provider: 'p', manga_id: 'm', manga_title: 'B', volume: 0, chapter: 1, chapter_title: 'One', format: 'CBZ', pages: 3, downloaded: '2026-12-01T10:00:00Z' },
  info: { size: 3000000, mtime: 1, pages: 3, image_formats: { jpeg: 2, png: 1 }, width: 800, height: 1200, min_width: 800, max_width: 1600, min_height: 1200, max_height: 1200, spreads: 1, read: '2026-12-13T10:00:00Z' },
  versions: [
    { id: 2, download: '/lib/B/1.cbz', kind: 'repack', steps: ['split spreads'], format: 'CBZ', size: 2000000, pages: 4, created: '2026-12-13T10:00:00Z', active: true },
    { id: 1, download: '/lib/B/1.cbz', kind: 'original', provider: 'p', file: '1-ab.cbz', format: 'CBZ', size: 3000000, pages: 3, created: '2026-12-01T10:00:00Z' }
  ]
}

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
          super(typeof input === 'string' && input.startsWith('/') ? `http://localhost${input}` : input, init)
        }
      }
    )
    vi.resetModules()
    const { default: ChapterInfoDialog } = await import('../ChapterInfoDialog.vue')
    const w = mount(ChapterInfoDialog, { props: { open: true, manga: 7, path: '/lib/B/1.cbz', title: '1' } })
    await flushPromises()
    expect(calls).toContain('GET /api/v1/library/mangas/7/chapter-info?path=%2Flib%2FB%2F1.cbz')
    expect(w.find('[data-test=info-pages]').text()).toBe('3 (jpeg 2, png 1)')
    expect(w.text()).toContain('mostly 800×1200 (width 800–1600, height 1200)')
    expect(w.find('[data-test=info-active]').text()).toBe('Repack: split spreads')
    expect(w.text()).toContain('pages: 4 → 3 (-1)')
  })
})
