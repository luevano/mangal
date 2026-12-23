import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'

const push = vi.fn()
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))
vi.mock('@/stores/status', () => ({ useStatus: () => ({ allows: () => true }) }))
vi.mock('@/api/client', async (original) => ({
  ...(await original<object>()),
  default: {
    GET: vi.fn(async () => ({
      data: {
        total: 1,
        mangas: [{ id: 5, title: 'Claymore', chapters: 6, sources: [] }],
        providers: []
      },
      response: new Response()
    })),
    POST: vi.fn(async () => ({ response: new Response() }))
  }
}))
import GoToSearch from '../GoToSearch.vue'
import { loadShortcuts } from '@/composables/shortcuts'

beforeEach(async () => {
  setActivePinia(createPinia())
  await loadShortcuts()
  vi.useFakeTimers()
})
afterEach(() => vi.useRealTimers())

const press = (key: string, init = {}) =>
  document.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, ...init }))
const all = () =>
  [...document.querySelectorAll<HTMLElement>('[data-test=goto-item]')].map(
    (e) => e.innerText || e.textContent!.trim()
  )

it('opens with ctrl+k, finds mangas and pages, enter goes to the one marked', async () => {
  const w = mount(GoToSearch, {
    props: { pages: [{ name: 'library', title: 'Library', icon: '' }] },
    attachTo: document.body
  })
  press('k', { ctrlKey: true })
  await flushPromises()
  const input = document.querySelector<HTMLInputElement>('[data-test=goto-input]')!
  expect(document.activeElement).toBe(input)
  expect(all()[0]).toBe('Library')

  input.value = 'clay'
  input.dispatchEvent(new Event('input'))
  await vi.advanceTimersByTimeAsync(200)
  await flushPromises()
  expect(all()).toEqual([
    expect.stringMatching(/^Claymore\s*6 chapters$/),
    'Search the providers for “clay”',
    'Find “clay” in the settings'
  ])
  input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }))
  await flushPromises()
  expect(push).toHaveBeenLastCalledWith({ name: 'library-manga', params: { id: 5 } })
  expect(document.querySelector('[data-test=goto-input]')).toBeNull()
  w.unmount()
})
