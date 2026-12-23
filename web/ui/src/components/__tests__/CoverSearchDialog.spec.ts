import { afterEach, describe, expect, it, vi } from 'vitest'
import { config, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub, teleport: true })

describe('CoverSearchDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('searches the sites by the title, keeps the picked one, and uses it', async () => {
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
          id: 5,
          source: 'al',
          file: 'al-x.jpg',
          hash: 'x',
          size: 1,
          added: ''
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
      return Response.json([])
    })
    vi.resetModules()
    const { default: Dialog } = await import('../CoverSearchDialog.vue')
    const w = mount(Dialog, { props: { manga: 7, title: 'Berserk' } })
    await flushPromises()
    await flushPromises()
    expect(w.find('[data-test=cover-site-mal]').exists()).toBe(false)
    await w.find('[data-test=cover-result]').trigger('click')
    await w.find('[data-test=keep-cover]').trigger('click')
    await flushPromises()
    expect(posts).toEqual([
      ['/api/v1/library/mangas/7/covers/from', { source: 'al', id: '30002', query: 'Berserk' }]
    ])
    expect(w.emitted('kept')).toHaveLength(1)
    expect(w.find('[data-test=keep-cover]').attributes('disabled')).toBeDefined()
    await w.find('[data-test=use-found-cover]').trigger('click')
    await flushPromises()
    expect(w.emitted('use')).toHaveLength(1)
  })
})
