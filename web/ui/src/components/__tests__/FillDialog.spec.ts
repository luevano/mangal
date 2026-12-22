import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('FillDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('picks where from, then plans and starts the job through the plan dialog', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: unknown }[] = []
    const plan = {
      provider: 'mango-mangadex',
      manga_id: 'md',
      manga_title: 'Dark Gathering',
      from: 'mango-mangapill',
      from_manga_title: 'Dark Gathering',
      folder: '/lib/Dark Gathering',
      found: [{ number: 1, title: 'Lie Low' }],
      not_found: [],
      downloaded: [],
      lines: ['get chapter 1 "Lie Low" from mango-mangapill ("Chapter 1")']
    }
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET' && input.url.includes('/search'))
        return Response.json([{ id: '2085', title: 'Dark Gathering' }])
      if (input.method === 'GET')
        return Response.json([
          { id: 'mango-mangadex', name: 'MangaDex' },
          { id: 'mango-mangapill', name: 'Mangapill' }
        ])
      posted.push({ url: input.url, body: await input.json() })
      const job = input.url.includes('apply=true')
        ? { job: { id: 3, title: 'Dark Gathering: chapter 1 from Mangapill' } }
        : {}
      return Response.json({ ...plan, ...job })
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
    const { default: FillDialog } = await import('../FillDialog.vue')
    const w = mount(FillDialog, {
      props: { open: false, provider: 'mango-mangadex', mangaId: 'md', title: 'Dark Gathering' }
    })
    await w.setProps({ open: true })
    await flushPromises()
    // not the manga's own provider
    await w.find('[data-test=fill-from]').trigger('click')
    expect(w.findAll('.dropdown-item').map((o) => o.text())).toEqual(['Mangapill'])
    // each with its icon
    expect(w.find('.dropdown-item .site-icon').exists()).toBe(true)
    await w.find('[data-test=fill-from]').trigger('click')
    // the title is there, searched on the other providers when asked; a result picks the manga
    expect(w.find('[data-test=multi-section]').exists()).toBe(false)
    await w.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(w.findAll('[data-test=provider]').map((x) => x.text())).toEqual([
      expect.stringContaining('Mangapill')
    ])
    await w.find('[data-test=multi-result]').trigger('click')
    expect(w.find('[data-test=fill-from]').text()).toBe('Mangapill')
    await w.find('input[placeholder="every unavailable one, or 1-2, 10-"]').setValue('1-2')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]!.url).toContain('/v1/providers/mango-mangadex/fill')
    expect(posted[0]!.url).not.toContain('apply')
    expect(posted[0]!.body).toEqual({
      manga_id: 'md',
      from: 'mango-mangapill',
      from_manga_id: '2085',
      chapters: '1-2'
    })
    // the plan dialog shows it, its button starts the job
    const { usePlan } = await import('@/stores/plan')
    const p = usePlan()
    expect(p.step).toBe('review')
    expect(p.plan?.lines).toEqual([expect.stringContaining('Lie Low')])
    expect(p.spec?.verb).toBe('Get them')
    await p.apply()
    expect(posted[1]!.url).toContain('apply=true')
    expect(p.result?.result?.summary).toBe('Queued: Dark Gathering: chapter 1 from Mangapill')
  })
})
