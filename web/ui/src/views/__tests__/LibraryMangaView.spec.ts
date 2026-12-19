import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'

const source = { provider: 'mango-mangadex', manga_id: 'md1', title: 'Berserk', current: true }

async function render(sources: unknown[], scopes = ['read', 'manage']) {
  const manga = { id: 7, title: 'Berserk', path: '/lib/Berserk', dir: 'Berserk', chapters: 0, sources, metadata_ids: [] }
  vi.stubGlobal('fetch', async (req: Request | string, init?: RequestInit) => {
    const input = typeof req === 'string' ? new Request(req, init) : req
    let out: unknown = []
    if (input.method === 'GET' && /\/v1\/library\/mangas\/7$/.test(new URL(input.url).pathname)) out = { manga, bindings: [], watches: [], marker: false, missing: false }
    if (input.method === 'GET' && new URL(input.url).pathname.endsWith('/v1/providers')) out = [{ id: 'mango-mangadex', name: 'MangaDex' }, { id: 'mango-mangapill', name: 'Mangapill' }]
    return new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } })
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
  const { default: LibraryMangaView } = await import('../LibraryMangaView.vue')
  const { usePlan } = await import('@/stores/plan')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = { name: 'r', kind: 'user', scopes, admin: false, hide_unavailable: true }
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/library/7')
  const w = mount(LibraryMangaView, { global: { plugins: [pinia, router], stubs: { teleport: true } }, attachTo: document.body })
  await flushPromises()
  const open = vi.spyOn(usePlan(), 'open').mockResolvedValue()
  return { w, open }
}

describe('LibraryMangaView badges', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('"no marker" writes the marker through its plan', async () => {
    const { w, open } = await render([source])
    await w.find('button[data-test=no-marker]').trigger('click')
    expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ title: 'Write the marker of Berserk', verb: 'Write' }))
  })

  it('"no provider" opens Link provider, whose plan links it', async () => {
    const { w, open } = await render([])
    expect(w.find('[data-test=change-provider]').exists()).toBe(false)
    await w.find('button[data-test=no-provider]').trigger('click')
    await flushPromises()
    const dialog = document.querySelector('.modal')!
    expect(dialog.querySelector('.modal-title')!.textContent).toBe('Link provider')
    const vm = w.vm as unknown as { move: { provider: string; manga_id: string }; planMove: () => void }
    Object.assign(vm.move, { provider: 'mango-mangadex', manga_id: 'md1' })
    vm.planMove()
    expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ title: 'Link Berserk to MangaDex', verb: 'Link provider' }))
  })

  it('a linked provider: the red button on its badge and More say Change provider', async () => {
    const { w, open } = await render([source])
    expect(w.find('[data-test=no-provider]').exists()).toBe(false)
    expect(w.find('[data-test=more-actions]').find('.bi-gear').exists()).toBe(true)
    const change = w.find('[data-test=change-provider]')
    expect(change.classes()).toContain('text-bg-danger')
    // one pill: the badge first, the button joined on its right
    const join = change.element.parentElement!
    expect(join.classList).toContain('badge-join')
    expect(join.firstElementChild!.querySelector('[data-test=source] , .badge')).not.toBeNull()
    expect(join.lastElementChild).toBe(change.element)
    await change.trigger('click')
    await flushPromises()
    expect(document.querySelector('.modal .modal-title')!.textContent).toBe('Change provider')
    const vm = w.vm as unknown as { move: { provider: string; manga_id: string }; planMove: () => void }
    Object.assign(vm.move, { provider: 'mango-mangadex', manga_id: 'md2' })
    vm.planMove()
    expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ title: 'Change the provider of Berserk to MangaDex', verb: 'Change provider' }))
  })

  it('Change provider: the providers with their icons, the search filled with the title', async () => {
    const { w, open } = await render([source])
    await w.find('[data-test=change-provider]').trigger('click')
    await flushPromises()
    const modal = document.querySelector('.modal')!
    ;(modal.querySelector('[data-test=pm-provider]') as HTMLElement).click()
    await flushPromises()
    const items = [...modal.querySelectorAll('.dropdown-item')]
    expect(items.map((i) => i.textContent!.trim())).toEqual(['MangaDex', 'Mangapill'])
    expect(items.every((i) => i.querySelector('.site-icon'))).toBe(true)
    ;(modal.querySelector('[data-test=pm-provider-mango-mangapill]') as HTMLElement).click()
    await flushPromises()
    expect(modal.querySelector('[data-test=pm-provider]')!.textContent!.trim()).toBe('Mangapill')
    expect((modal.querySelector('[data-test=pm-query] input, input[type=search]') as HTMLInputElement).value).toBe('Berserk')
    ;(modal.querySelector('[data-test=form-submit]') as HTMLButtonElement).click()
    await flushPromises()
    expect(open).toHaveBeenLastCalledWith(expect.objectContaining({ title: 'Change the provider of Berserk to Mangapill' }))
  })

  it('without the permissions the badges are plain', async () => {
    const { w } = await render([], ['read'])
    expect(w.find('span[data-test=no-provider]').exists()).toBe(true)
    expect(w.find('span[data-test=no-marker]').exists()).toBe(true)
    expect(w.find('button[data-test=no-provider]').exists()).toBe(false)
  })
})
