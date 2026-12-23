import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('AddToLibraryDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('plans with what a download would bind, then hands the choices to the plan dialog', async () => {
    setActivePinia(createPinia())
    const posted: { url: string; body: Record<string, unknown> }[] = []
    // the metadata sources through the typed client (a Request), the plans through fetchJSON (a path)
    vi.stubGlobal('fetch', async (input: Request | string, init?: RequestInit) => {
      if (typeof input !== 'string')
        return Response.json(
          input.url.includes('/processing/profiles')
            ? []
            : [{ code: 'al', name: 'AniList', enabled: true, match_score: 0.85 }]
        )
      const body = JSON.parse(String(init?.body)) as Record<string, unknown>
      posted.push({ url: input, body })
      const bindings = (body.bindings as object[] | undefined) ?? [
        { source: 'al', id: '1', origin: 'automatic', score: 0.8, default: true }
      ]
      return Response.json({
        applied: false,
        plan: {
          kind: 'add',
          lines: [],
          hash: 'h',
          detail: { Folder: 'Dark Gathering', Bindings: bindings }
        }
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
    const { default: AddToLibraryDialog } = await import('../AddToLibraryDialog.vue')
    const w = mount(AddToLibraryDialog, {
      props: { open: false, provider: 'mango-mangadex', mangaId: 'md', title: 'Dark Gathering' }
    })
    await w.setProps({ open: true })
    await flushPromises()
    expect(posted[0]!.body).toEqual({ provider: 'mango-mangadex', manga_id: 'md' })
    expect(w.find('[data-test=add-folder]').text()).toBe('Dark Gathering')
    expect(w.find('[data-test=add-bindings]').text()).toContain('80%')

    // approved, watched, everything downloaded: the request carries the bindings as chosen
    await w.find('[data-test=add-bindings] .dropdown-toggle').trigger('click')
    await w.find('[data-test=approve]').trigger('click')
    await flushPromises()
    await w.find('[data-test=watch-started]').setValue(true)
    // some of its chapters: only a selection can be sent
    await w.find('#add-download-some').setValue(true)
    await w.find('[data-test=add-chapters]').setValue('1, 5-')
    expect(w.find('[data-test=add-submit]').attributes('disabled')).toBeUndefined()
    await w.find('[data-test=add-chapters]').setValue('1, x')
    expect(w.find('[data-test=add-submit]').attributes('disabled')).toBeDefined()
    await w.find('[data-test=add-chapters]').setValue('1, 5-6, 11-')
    // its own processing: split
    await w.find('[data-test=processing-pick]').setValue('custom')
    await w.find('[data-test=processing-split]').setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    const { usePlan } = await import('@/stores/plan')
    const p = usePlan()
    expect(p.spec?.verb).toBe('Add')
    expect(posted[posted.length - 1]!.body).toEqual({
      provider: 'mango-mangadex',
      manga_id: 'md',
      bindings: [{ source: 'al', id: '1', origin: 'automatic', score: 0.8, approved: true }],
      watch: 'started',
      download: '1, 5-6, 11-',
      processing: { split: true }
    })
  })

  it('offers another provider of the library manga that has it from another provider', async () => {
    setActivePinia(createPinia())
    const posted: Record<string, unknown>[] = []
    vi.stubGlobal('fetch', async (input: Request | string, init?: RequestInit) => {
      if (typeof input !== 'string') return Response.json([])
      const body = JSON.parse(String(init?.body)) as Record<string, unknown>
      posted.push(body)
      const Folder = body.as_source_of ? 'Dark Gathering' : 'Dark Gathering [md]'
      return Response.json({
        applied: false,
        plan: {
          kind: 'add',
          lines: [],
          hash: 'h',
          detail: {
            Folder,
            Bindings: [],
            Other: {
              ID: 7,
              Title: 'Dark Gathering',
              Provider: 'mango-mp',
              Folder: 'Dark Gathering'
            }
          }
        }
      })
    })
    vi.resetModules()
    const { default: AddToLibraryDialog } = await import('../AddToLibraryDialog.vue')
    const w = mount(AddToLibraryDialog, {
      props: { open: false, provider: 'mango-mangadex', mangaId: 'md', title: 'Dark Gathering' }
    })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.find('[data-test=add-folder]').text()).toBe('Dark Gathering [md]')
    expect(w.text()).toMatch(/Another provider of Dark Gathering \(from\s+mango-mp\)/)

    await w.find('[data-test=add-as-source]').setValue(true)
    await flushPromises()
    expect(posted[posted.length - 1]).toMatchObject({ as_source_of: 7 })
    expect(w.find('[data-test=add-folder]').text()).toBe('Dark Gathering')

    await w.find('[data-test=add-own-folder]').setValue(true)
    await flushPromises()
    expect(posted[posted.length - 1]).not.toHaveProperty('as_source_of')
  })
})
