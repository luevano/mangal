import { afterEach, expect, it, vi } from 'vitest'
import { config, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

Object.assign(config.global.stubs, { RouterLink: RouterLinkStub, teleport: true })
afterEach(() => vi.unstubAllGlobals())

it('an id of a site the server does not ask is only a link', async () => {
  setActivePinia(createPinia())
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
  vi.stubGlobal('fetch', async () =>
    Response.json([{ code: 'al', key: 'anilist', name: 'AniList', url: '', enabled: true }])
  )
  vi.resetModules()
  const { default: MetaIDs } = await import('../MetaIDs.vue')
  const w = mount(MetaIDs, {
    props: {
      local: true,
      ids: [
        { source: 'al', id: '30002' },
        { source: 'ap', id: 'berserk' }
      ]
    }
  })
  await flushPromises()
  const [al, ap] = w.findAll('[data-test=meta-badge]')
  await al!.find('button').trigger('click')
  await ap!.find('button').trigger('click')
  expect(al!.findAll('.dropdown-item').length).toBeGreaterThan(1)
  expect(ap!.findAll('.dropdown-item').map((i) => i.attributes('href'))).toEqual([
    'https://www.anime-planet.com/manga/berserk'
  ])
})
