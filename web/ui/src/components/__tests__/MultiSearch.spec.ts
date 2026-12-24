import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub, config } from '@vue/test-utils'

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub })

describe('MultiSearch', () => {
  beforeEach(() => localStorage.clear())
  afterEach(() => vi.unstubAllGlobals())

  it('searches when asked, each provider under its line, with switches of its own', async () => {
    let slow: (r: Response) => void = () => {}
    const searched: string[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      const url = new URL(input.url)
      if (url.pathname === '/api/v1/providers')
        return Response.json([
          { id: 'a', name: 'Alpha' },
          { id: 'b', name: 'Beta' },
          { id: 'c', name: 'Gamma' },
          { id: 'own', name: 'Own' }
        ])
      const provider = url.pathname.split('/')[4]!
      searched.push(`${provider}: ${url.searchParams.get('q')}`)
      if (provider === 'a') return new Promise<Response>((resolve) => (slow = resolve))
      if (provider === 'b') return Response.json({ error: 'search: page 1: down' }, { status: 422 })
      return Response.json([{ id: 'c1', title: 'Frieren' }])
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
    const { createPinia, setActivePinia } = await import('pinia')
    setActivePinia(createPinia())
    const { default: MultiSearch } = await import('../MultiSearch.vue')
    localStorage.setItem('mangal.search.providers', JSON.stringify(['a', 'b', 'own']))
    // a dialog's: the title is there, nothing is searched until asked
    const w = mount(MultiSearch, { props: { query: 'frieren', exclude: 'own' } })
    await flushPromises()
    expect(searched).toEqual([])
    const line = (id: string) => w.find(`[data-provider=${id}]`)
    const shown = () => w.findAll('[data-test=provider]').map((r) => r.attributes('data-provider'))
    const on = (id: string) =>
      (w.find(`[data-test=searched-${id}]`).element as HTMLInputElement).checked
    // the ones left out are folded, under the others
    expect(shown()).toEqual(['a', 'b'])
    await w.find('[data-test=left-out]').trigger('click')
    expect(shown()).toEqual(['a', 'b', 'c'])
    expect([on('a'), on('b'), on('c')]).toEqual([true, true, false])

    // its switches start as the providers page's and never change them
    await w.find('[data-test=searched-c]').trigger('change')
    expect(on('c')).toBe(true)
    expect(JSON.parse(localStorage.getItem('mangal.search.providers')!)).toEqual(['a', 'b', 'own'])

    await w.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(searched.sort()).toEqual(['a: frieren', 'b: frieren', 'c: frieren'])
    // each provider's under its own line, as it answers
    expect(line('a').text().includes('Searching…')).toBe(true)
    expect(line('a').find('[data-test=multi-section]').exists()).toBe(false)
    expect(line('b').find('[data-test=multi-error]').text()).toBe('Search failed: down')
    expect(line('b').find('[data-test=error-whole]').exists()).toBe(false)
    await w.find('[data-test=error-b]').trigger('click')
    expect(line('b').find('[data-test=error-whole]').text()).toBe('search: page 1: down')
    // the failed one goes last
    expect(shown()).toEqual(['a', 'c', 'b'])
    await line('c').find('[data-test=multi-result]').trigger('click')
    expect(w.emitted('pick')?.[0]).toEqual(['c', { id: 'c1', title: 'Frieren' }])
    slow(Response.json([{ id: 'a1', title: 'Frieren A' }]))
    await flushPromises()
    expect(line('a').text()).toContain('Frieren A')
    expect(line('a').text().includes('Searching…')).toBe(false)
    await w.find('[data-test=fold-a]').trigger('click')
    expect(line('a').find('[data-test=multi-result]').exists()).toBe(false)

    // another search box takes what they answered, the failed one too; the same search again asks
    searched.length = 0
    const other = mount(MultiSearch, { props: { query: 'Frieren' } })
    await flushPromises()
    await other.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(searched).toEqual(['own: Frieren'])
    expect(other.find('[data-test=multi-error]').exists()).toBe(true)
    await other.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(searched).toContain('b: Frieren')
    other.unmount()

    // one provider's own search leaves the others' results
    searched.length = 0
    await w.find('[data-test=open-search-c]').trigger('click')
    await w.find('[data-test=search-c] [data-test=search-input]').setValue('other')
    await w.find('[data-test=search-c] [data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(searched).toEqual(['c: other'])
    expect(line('b').find('[data-test=multi-error]').exists()).toBe(true)
    // the focus elsewhere for a while: a button again
    vi.useFakeTimers()
    await w.find('[data-test=search-c] input').trigger('focusout')
    vi.advanceTimersByTime(5000)
    await w.vm.$nextTick()
    expect(w.find('[data-test=search-c]').exists()).toBe(true)
    vi.advanceTimersByTime(1500)
    await w.vm.$nextTick()
    expect(w.find('[data-test=search-c]').exists()).toBe(false)
    expect(w.find('[data-test=open-search-c]').exists()).toBe(true)
    vi.useRealTimers()
    w.unmount()

    // the providers page's follows its address, with the switches everyone starts from
    searched.length = 0
    const page = mount(MultiSearch, { props: { page: true, query: 'x' } })
    await flushPromises()
    expect(searched).toEqual(['a: x', 'b: x', 'own: x'])
    await page.setProps({ query: 'x', one: 'c' })
    await flushPromises()
    expect(searched.slice(3)).toEqual(['c: x'])
    await page.find('[data-test=open-id]').trigger('click')
    expect(page.emitted('open')?.[0]).toEqual(['c', 'x'])
    // a link to a provider opens its line, nothing searched
    await page.setProps({ query: '', one: 'b' })
    expect(page.find('[data-test=search-b]').exists()).toBe(true)
    expect(searched.length).toBe(4)
    await page.setProps({ query: '', one: undefined })
    expect(page.find('[data-test=multi-section]').exists()).toBe(false)
    await page.find('[data-test=searched-b]').trigger('change')
    expect(JSON.parse(localStorage.getItem('mangal.search.providers')!)).toEqual(['a', 'own'])
  })
})
