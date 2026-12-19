import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

async function mountDialog(asked: string[] = [], left = 2, right = 3) {
  setActivePinia(createPinia())
  vi.stubGlobal('fetch', async (input: Request | string) => {
    const req = typeof input === 'string' ? new Request(`http://localhost${input}`) : input
    const url = new URL(req.url)
    if (!url.pathname.endsWith('/pages')) return Response.json([])
    asked.push(url.search)
    const n = url.searchParams.get('version') === '2' ? right : left
    return Response.json({
      format: 'CBZ',
      pages: [...Array(n).keys()].map((index) => ({
        index,
        name: `${index}.png`,
        size: 1,
        type: 'image/png'
      }))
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
  const { default: CompareDialog } = await import('../CompareDialog.vue')
  const w = mount(CompareDialog, {
    props: {
      open: true,
      manga: 7,
      path: '/lib/B/1.cbz',
      left: { version: 1, label: 'Original' },
      right: { version: 2, label: 'Repack' }
    }
  })
  await flushPromises()
  return w
}
const srcs = (w: Awaited<ReturnType<typeof mountDialog>>) =>
  w.findAll('[data-test=compare-image]').map((i) => i.attributes('src')!.replace(/\?.*/, ''))

describe('CompareDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('a side shifted a page stays shifted: page N on the left shows N+1 on the right', async () => {
    const w = await mountDialog([], 3, 4)
    await w.findAll('[data-test=compare-side-next]')[1]!.trigger('click')
    expect(srcs(w)).toEqual([
      '/api/v1/library/mangas/7/pages/0',
      '/api/v1/library/mangas/7/pages/1'
    ])
    expect(w.find('[data-test=compare-page]').text()).toBe('page 1 of 4')
    expect(w.find('[data-test=compare-offset]').text()).toBe('right +1')
    await w.find('[data-test=compare-next]').trigger('click')
    await w.find('[data-test=compare-dialog] [tabindex]').trigger('keydown', { key: 'ArrowRight' })
    expect(srcs(w)).toEqual([
      '/api/v1/library/mangas/7/pages/2',
      '/api/v1/library/mangas/7/pages/3'
    ])
    // both at their last page
    expect(w.find('[data-test=compare-next]').attributes('disabled')).toBeDefined()
    await w.find('[data-test=compare-prev]').trigger('click')
    expect(w.findAll('[data-test=compare-side-page]').map((s) => s.text())).toEqual([
      'page 2 of 3',
      'page 3 of 4'
    ])
    // swapped: the offset follows the sides
    await w.find('[data-test=compare-swap]').trigger('click')
    expect(w.find('[data-test=compare-offset]').text()).toBe('left +1')
    await w.find('[data-test=compare-line-up]').trigger('click')
    expect(w.find('[data-test=compare-offset]').exists()).toBe(false)
    expect(w.findAll('[data-test=compare-side-page]').map((s) => s.text())).toEqual([
      'page 2 of 4',
      'page 2 of 3'
    ])
  })

  it("a side's own buttons and keys move only that side", async () => {
    const w = await mountDialog([], 3, 4)
    const keys = w.find('[data-test=compare-dialog] [tabindex]')
    await w.findAll('[data-test=compare-side-next]')[0]!.trigger('click')
    expect(w.findAll('[data-test=compare-side-page]').map((s) => s.text())).toEqual([
      'page 2 of 3',
      'page 1 of 4'
    ])
    await keys.trigger('keydown', { key: '}' })
    await keys.trigger('keydown', { key: '}' })
    await keys.trigger('keydown', { key: '[' })
    expect(w.findAll('[data-test=compare-side-page]').map((s) => s.text())).toEqual([
      'page 1 of 3',
      'page 3 of 4'
    ])
    // a side stops at its own ends
    expect(w.findAll('[data-test=compare-side-prev]')[0]!.attributes('disabled')).toBeDefined()
    await keys.trigger('keydown', { key: '}' })
    await keys.trigger('keydown', { key: '}' })
    expect(w.findAll('[data-test=compare-side-page]').map((s) => s.text())).toEqual([
      'page 1 of 3',
      'page 4 of 4'
    ])
  })

  it('names a version side as its row does: provider badge, title, kind', async () => {
    const w = await mountDialog()
    const about = {
      id: 2,
      download: '/lib/B/1.cbz',
      kind: 'provider',
      provider: 'q',
      manga_title: 'B (Colored)',
      format: 'CBZ',
      size: 2048,
      created: ''
    }
    await w.setProps({
      right: { version: 2, label: 'From q: B (Colored)', about },
      versions: [about],
      mangaTitle: 'B'
    })
    const right = w.findAll('[data-test=compare-side-label]')[1]!
    expect(right.find('[data-test=version-label-provider]').text()).toBe('q')
    expect(right.find('[data-test=version-title] strong').text()).toBe('(Colored)')
    expect(right.text()).not.toContain('From q')
    expect(w.findAll('[data-test=compare-side-label]')[0]!.text()).toBe('Original')
  })

  it('scrolls together while locked, each on its own once unlocked', async () => {
    const w = await mountDialog()
    const [a, b] = w.findAll('[data-test=compare-pane]').map((p) => p.element as HTMLElement)
    for (const p of [a!, b!]) {
      Object.defineProperty(p, 'scrollHeight', { value: 1000 })
      Object.defineProperty(p, 'clientHeight', { value: 500 })
    }
    a!.scrollTop = 250
    await w.findAll('[data-test=compare-pane]')[0]!.trigger('scroll')
    expect(b!.scrollTop).toBe(250)
    expect((w.find('[data-test=compare-lock]').element as HTMLInputElement).checked).toBe(true)
    await w.find('[data-test=compare-lock]').setValue(false)
    await new Promise((r) => requestAnimationFrame(r))
    a!.scrollTop = 400
    await w.findAll('[data-test=compare-pane]')[0]!.trigger('scroll')
    expect(b!.scrollTop).toBe(250)
  })

  it('shows both versions page by page, zoomed together', async () => {
    const asked: string[] = []
    const w = await mountDialog(asked)
    expect(
      asked.some((q) => q.includes('version=1')) && asked.some((q) => q.includes('version=2'))
    ).toBe(true)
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
