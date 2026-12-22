import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h } from 'vue'

afterEach(() => vi.unstubAllGlobals())

// "Refresh the data" (the provider badge's menu) is elsewhere on the page: the list shows it's
// being asked, then loads again
it('spins while the data is refreshed, then lists again', async () => {
  setActivePinia(createPinia())
  let answer: (r: Response) => void = () => {}
  let lists = 0
  vi.stubGlobal('fetch', async (input: Request) => {
    if (input.method === 'POST') return new Promise<Response>((resolve) => (answer = resolve))
    lists++
    return Response.json([], { headers: { Age: lists === 1 ? '300' : '0' } })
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
  const { useStatus } = await import('@/stores/status')
  useStatus().me = {
    name: 'ana',
    kind: 'user',
    scopes: ['read', 'browse', 'manage'],
    admin: false,
    hide_unavailable: true
  }
  const { useProviderChapters } = await import('@/composables/providerChapters')
  const { default: ListedAge } = await import('../ListedAge.vue')
  const { default: RefreshDataButton } = await import('../RefreshDataButton.vue')
  const refreshed = vi.fn()
  const w = mount(
    defineComponent(() => {
      const found = useProviderChapters(() => ({ provider: 'p', manga_id: 'm' }), refreshed)
      void found.reload()
      return () => [h(ListedAge, { found }), h(RefreshDataButton, { provider: 'p', mangaId: 'm' })]
    })
  )
  await w.vm.$nextTick()
  expect(w.find('[data-test=finding]').exists()).toBe(true)
  await flushPromises()
  const age = () => w.find('[data-test=found-age]').text()
  expect(age()).toContain('5')
  const spins = () => w.find('[data-test=refresh-found] .spinner-border').exists()
  expect(spins()).toBe(false)

  await w.find('[data-test=refresh-data]').trigger('click')
  expect(spins()).toBe(true)
  answer(new Response(null, { status: 204 }))
  await flushPromises()
  expect(spins()).toBe(false)
  expect(lists).toBe(2)
  expect(age()).not.toContain('5')
  expect(refreshed).toHaveBeenCalledTimes(1)
})
