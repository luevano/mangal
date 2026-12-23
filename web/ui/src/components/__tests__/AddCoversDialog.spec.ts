import { afterEach, describe, expect, it, vi } from 'vitest'
import { config, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub })

describe('AddCoversDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('adds covers picked from both tabs, with volumes of a manga', async () => {
    setActivePinia(createPinia())
    const posts: unknown[] = []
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
    vi.stubGlobal('fetch', async (input: Request) => {
      const url = new URL(input.url)
      if (input.method === 'POST') {
        posts.push([url.pathname, await input.json()])
        return Response.json({
          added: [{ id: 5, source: 'al', file: 'al-x.jpg', hash: 'x', size: 1, added: '' }]
        })
      }
      if (url.pathname.endsWith('/metadata/sources'))
        return Response.json([
          { code: 'al', key: 'anilist', name: 'AniList', url: '', enabled: true },
          { code: 'mal', key: 'mal', name: 'MyAnimeList', url: '', enabled: false }
        ])
      if (url.pathname.endsWith('/metadata/al/search'))
        return Response.json([
          {
            source: 'al',
            id: '30002',
            title: url.searchParams.get('q'),
            cover: 'https://i/x.jpg',
            url: '',
            score: 1,
            bad: false
          }
        ])
      if (url.pathname.endsWith('/v1/providers'))
        return Response.json([
          { id: 'dex', name: 'Dex', version: '1', disabled: false, traits: { covers: true } }
        ])
      if (url.pathname.endsWith('/providers/dex/search'))
        return Response.json([{ id: 'm', title: 'Berserk', cover: 'https://i/m.jpg' }])
      if (url.pathname.endsWith('/providers/dex/manga/covers'))
        return Response.json([
          { url: 'https://i/1.jpg', volume: '1', locale: 'ja' },
          { url: 'https://i/2.jpg', volume: '2', locale: 'ja' },
          { url: 'https://i/1en.jpg', volume: '1', locale: 'en' }
        ])
      return Response.json([])
    })
    vi.resetModules()
    const { default: Dialog } = await import('../AddCoversDialog.vue')
    const w = mount(Dialog, { props: { manga: 7, title: 'Berserk' } })
    await flushPromises()
    await flushPromises()
    const sites = w.find('[data-test=covers-sites]')
    // nothing is searched until asked, in either tab
    expect(w.find('[data-test=multi-result]').exists()).toBe(false)
    await sites.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    expect(sites.findAll('[data-test=provider]')).toHaveLength(1)
    await sites.find('[data-test=fold-al]').trigger('click')
    expect(sites.find('[data-test=multi-result]').exists()).toBe(false)
    await sites.find('[data-test=fold-al]').trigger('click')
    await sites.find('[data-test=multi-result]').trigger('click')

    await w.findAll('[role=group] button')[1]!.trigger('click')
    await flushPromises()
    const provs = w.find('[data-test=covers-providers]')
    await provs.find('[data-test=search-submit]').trigger('click')
    await flushPromises()
    await provs.find('[data-test=card-covers]').trigger('click')
    await flushPromises()
    await flushPromises()
    expect(w.find('.card-opened').element.nextElementSibling?.className).toBe('under')
    await w.find('[data-test=volumes-locale]').setValue('ja')
    await w.find('[data-test=volumes-all]').trigger('click')
    expect(w.findAll('[data-test=picked-cover]')).toHaveLength(3)
    // several can't be used at once
    expect(w.find('[data-test=use-found-cover]').exists()).toBe(false)
    await w.find('[data-test=add-covers]').trigger('click')
    await flushPromises()
    const from = '/api/v1/library/mangas/7/covers/from'
    expect(posts).toEqual([
      [from, { source: 'al', id: '30002', query: 'Berserk', covers: [] }],
      [
        from,
        { source: 'dex', id: 'm', query: 'Berserk', covers: ['https://i/1.jpg', 'https://i/2.jpg'] }
      ]
    ])
    expect(w.emitted('added')).toHaveLength(1)
    expect(w.emitted('close')).toHaveLength(1)
  })
})
