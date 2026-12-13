import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('CompareDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('shows both versions page by page, zoomed together', async () => {
    setActivePinia(createPinia())
    const asked: string[] = []
    vi.stubGlobal('fetch', async (input: Request | string) => {
      const req = typeof input === 'string' ? new Request(`http://localhost${input}`) : input
      const url = new URL(req.url)
      asked.push(url.search)
      const n = url.searchParams.get('version') === '2' ? 3 : 2
      return Response.json({ format: 'CBZ', pages: [...Array(n).keys()].map((index) => ({ index, name: `${index}.png`, size: 1, type: 'image/png' })) })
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
    const { default: CompareDialog } = await import('../CompareDialog.vue')
    const w = mount(CompareDialog, { props: { open: true, manga: 7, path: '/lib/B/1.cbz', left: { version: 1, label: 'Original' }, right: { version: 2, label: 'Repack' } } })
    await flushPromises()
    expect(asked.some((q) => q.includes('version=1')) && asked.some((q) => q.includes('version=2'))).toBe(true)
    expect(w.find('[data-test=compare-page]').text()).toBe('page 1 of 3')
    let imgs = w.findAll('[data-test=compare-image]')
    expect(imgs.map((i) => i.attributes('src'))).toEqual([
      '/api/v1/library/mangas/7/pages/0?path=%2Flib%2FB%2F1.cbz&version=1',
      '/api/v1/library/mangas/7/pages/0?path=%2Flib%2FB%2F1.cbz&version=2'
    ])
    await w.find('[data-test=compare-zoom-in]').trigger('click')
    imgs = w.findAll('[data-test=compare-image]')
    expect(imgs.map((i) => i.attributes('style'))).toEqual(['width: 125%;', 'width: 125%;'])
    await w.find('[data-test=compare-next]').trigger('click')
    await w.find('[data-test=compare-next]').trigger('click')
    expect(w.find('[data-test=compare-page]').text()).toBe('page 3 of 3')
    // the original has 2 pages
    expect(w.findAll('[data-test=compare-image]')).toHaveLength(1)
    expect(w.text()).toContain('no page 3')
  })
})
