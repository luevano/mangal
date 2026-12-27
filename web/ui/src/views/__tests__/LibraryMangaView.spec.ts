import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'

const source = { provider: 'mango-mangadex', manga_id: 'md1', title: 'Berserk', current: true }

// the provider's chapters: 1 downloaded, 2 and 3 not, 4 unavailable
const providerList = [
  { volume: 0, number: 1, title: 'One', downloaded: true, path: '/lib/Berserk/1.cbz', reads: 0 },
  {
    volume: 0,
    number: 2,
    title: 'Two',
    url: 'https://md/c/2',
    downloaded: false,
    reads: 0,
    next: true
  },
  { volume: 0, number: 3, title: 'Three', url: 'https://md/c/3', downloaded: false, reads: 0 },
  {
    volume: 0,
    number: 4,
    title: 'Four',
    downloaded: false,
    unavailable: 'external',
    external_url: 'https://x.test/4',
    reads: 0
  }
]
// whether the server keeps a list (cached=true answers it, else 204)
let kept = false
const libraryChapter = {
  download: {
    path: '/lib/Berserk/1.cbz',
    provider: 'mango-mangadex',
    manga_id: 'md1',
    manga_title: 'Berserk',
    volume: 0,
    chapter: 1,
    chapter_title: 'One',
    format: 'CBZ',
    pages: 3,
    downloaded: '2026-12-01T00:00:00Z'
  },
  reads: 0
}

// layout: the user's saved chapter columns (GET /v1/me/ui/columns.chapters); puts: what's saved
async function render(
  sources: unknown[],
  scopes = ['read', 'manage'],
  downloaded: unknown[] = [],
  versions: unknown[] = [],
  title = 'Berserk',
  layout: unknown = null
) {
  const manga = {
    id: 7,
    title,
    path: '/lib/Berserk',
    dir: 'Berserk',
    chapters: 0,
    sources,
    metadata_ids: []
  }
  const posts: { path: string; body: unknown }[] = []
  const gets: string[] = []
  const puts: { path: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (req: Request | string, init?: RequestInit) => {
    const input = typeof req === 'string' ? new Request(req, init) : req
    const path = new URL(input.url).pathname
    let out: unknown = []
    if (input.method === 'GET') gets.push(path)
    if (input.method === 'GET' && /\/v1\/library\/mangas\/7$/.test(path))
      out = { manga, bindings: [], watches: [], marker: false, missing: false }
    if (input.method === 'GET' && path.endsWith('/v1/providers'))
      out = [
        { id: 'mango-mangadex', name: 'MangaDex' },
        { id: 'mango-mangapill', name: 'Mangapill' }
      ]
    if (input.method === 'GET' && path.endsWith('/v1/library/mangas/7/chapters')) out = downloaded
    if (path.endsWith('/v1/library/mangas/7/volumes'))
      out = {
        manga: 7,
        volumes: [{ number: 2, chapters: [{ number: 2.5, path: 'Berserk/2.5.cbz', size: 1 }] }],
        loose: []
      }
    if (input.method === 'GET' && path.endsWith('/v1/library/mangas/7/versions'))
      out = { versions, effective: { webp: true, quality: 90 }, profile: 'Small' }
    if (input.method === 'GET' && path.endsWith('/v1/providers/mango-mangadex/chapters')) {
      if (new URL(input.url).searchParams.has('cached')) {
        gets[gets.length - 1] += '?cached'
        if (!kept) return new Response(null, { status: 204 })
      }
      return new Response(JSON.stringify(providerList), {
        headers: {
          'Content-Type': 'application/json',
          Age: '0',
          'Mangal-Expires-In': String(30 * 60),
          'Mangal-Cache': 'shared'
        }
      })
    }
    if (input.method === 'GET' && path.endsWith('/v1/downloads/processing'))
      out = { format: 'CBZ', processing: { webp: true, quality: 90 }, profile: 'Small', library: 7 }
    if (input.method === 'GET' && path.endsWith('/v1/me/ui/columns.chapters'))
      out = { value: layout }
    if (input.method === 'PUT') puts.push({ path, body: await input.clone().json() })
    if (input.method === 'POST') {
      posts.push({ path, body: await input.clone().json() })
      if (path.endsWith('/v1/downloads')) out = { id: 9, title: 'Berserk: chapters 2-3 (2)' }
      if (path.endsWith('/v1/history/mark')) out = { chapters: 1, changed: 1, synced: [] }
    }
    return new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } })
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
  const { default: LibraryMangaView } = await import('../LibraryMangaView.vue')
  const { usePlan } = await import('@/stores/plan')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = { name: 'r', kind: 'user', scopes, admin: false, hide_unavailable: true }
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/library/7')
  const w = mount(LibraryMangaView, {
    global: { plugins: [pinia, router] },
    attachTo: document.body
  })
  await flushPromises()
  const open = vi.spyOn(usePlan(), 'open').mockResolvedValue()
  return { w, open, posts, gets, puts, router }
}

describe('LibraryMangaView badges', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('"no marker" writes the marker through its plan', async () => {
    const { w, open } = await render([source])
    await w.find('button[data-test=no-marker]').trigger('click')
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Write the marker of Berserk', verb: 'Write' })
    )
  })

  it('"no provider" opens Link provider, whose plan links it', async () => {
    const { w, open } = await render([])
    expect(w.find('[data-test=change-provider]').exists()).toBe(false)
    await w.find('button[data-test=no-provider]').trigger('click')
    await flushPromises()
    const dialog = document.querySelector('.modal')!
    expect(dialog.querySelector('.modal-title')!.textContent).toBe('Link Berserk to a provider')
    const vm = w.vm as unknown as {
      move: { provider: string; manga_id: string }
      planMove: () => void
    }
    Object.assign(vm.move, { provider: 'mango-mangadex', manga_id: 'md1' })
    vm.planMove()
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Link Berserk to MangaDex', verb: 'Link provider' })
    )
  })

  it('a scanned folder without a title: Link names its folder', async () => {
    const { w, open } = await render([], undefined, [], [], '')
    const vm = w.vm as unknown as {
      move: { provider: string; manga_id: string }
      planMove: () => void
    }
    Object.assign(vm.move, { provider: 'mango-mangadex', manga_id: 'md1' })
    vm.planMove()
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Link Berserk to MangaDex' })
    )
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
    expect(document.querySelector('.modal .modal-title')!.textContent).toBe(
      'Change the provider of Berserk'
    )
    const vm = w.vm as unknown as {
      move: { provider: string; manga_id: string }
      planMove: () => void
    }
    Object.assign(vm.move, { provider: 'mango-mangadex', manga_id: 'md2' })
    vm.planMove()
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({
        title: 'Change the provider of Berserk to MangaDex',
        verb: 'Change provider'
      })
    )
  })

  it('Change provider: every provider searched for the title, or an id on one', async () => {
    const { w, open } = await render([source])
    await w.find('[data-test=change-provider]').trigger('click')
    await flushPromises()
    const modal = document.querySelector('.modal')!
    const site = modal.querySelector('[data-test=pm-provider]') as HTMLSelectElement
    expect([...site.options].map((o) => o.text)).toEqual(['Provider', 'MangaDex', 'Mangapill'])
    site.value = 'mango-mangapill'
    site.dispatchEvent(new Event('change'))
    await flushPromises()
    expect(
      (modal.querySelector('[data-test=pm-query] input, input[type=search]') as HTMLInputElement)
        .value
    ).toBe('Berserk')
    // nothing goes without a manga of it
    const submit = modal.querySelector('[data-test=form-submit]') as HTMLButtonElement
    expect(submit.disabled).toBe(true)
    const id = modal.querySelector('[data-test=pm-id]') as HTMLInputElement
    id.value = 'mp1'
    id.dispatchEvent(new Event('input'))
    await flushPromises()
    submit.click()
    await flushPromises()
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Change the provider of Berserk to Mangapill' })
    )
  })

  it('More again opens every setting by section, each to its own form', async () => {
    const { w, posts } = await render([source])
    const more = w.find('[data-test=more-actions] button')
    await more.trigger('click')
    expect(w.find('[data-test=more-actions] [data-test=move]').exists()).toBe(true)
    expect(document.querySelector('[data-test=manga-settings]')).toBeNull()
    await more.trigger('click')
    const box = document.querySelector('[data-test=manga-settings]')!
    const sections = [...box.querySelectorAll('.form-section')].map((s) =>
      s.getAttribute('data-test')
    )
    expect(sections).toEqual([
      'settings-provider',
      'settings-bindings',
      'settings-watch',
      'settings-ahead',
      'settings-folder',
      'settings-volumes',
      'settings-processing',
      'settings-remove'
    ])
    // Watch asks how first (the app's WatchDialog), nothing is watched by the click
    ;(box.querySelector('[data-test=settings-more-watch]') as HTMLElement).click()
    await flushPromises()
    const { useWatching } = await import('@/stores/watching')
    expect(useWatching().asked).toMatchObject({ provider: 'mango-mangadex', mangaId: 'md1' })
    expect(posts).toEqual([])
    ;(box.querySelector('[data-test=settings-move]') as HTMLElement).click()
    await flushPromises()
    expect(document.body.textContent).toContain('Change the provider of Berserk')
  })

  it('without the permissions the badges are plain', async () => {
    const { w } = await render([], ['read'])
    expect(w.find('span[data-test=no-provider]').exists()).toBe(true)
    expect(w.find('span[data-test=no-marker]').exists()).toBe(true)
    expect(w.find('button[data-test=no-provider]').exists()).toBe(false)
  })
})

describe('LibraryMangaView provider chapters', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
    kept = false
  })
  const all = ['read', 'manage', 'browse', 'online', 'download']

  it('the empty page points to Find chapters, next to the accent buttons', async () => {
    const { w } = await render([source], all)
    expect(w.find('[data-test=find-hint]').text()).toContain('Find chapters lists the ones on')
    const find = w.find('[data-test=find-chapters]')
    expect(find.classes()).toContain('btn-outline-primary')
    expect(find.find('.bi-search').exists()).toBe(true)
    expect(w.find('[data-test=download-missing]').classes()).toContain('btn-primary')
    expect(w.find('[data-test=clear-found]').exists()).toBe(false)
  })

  it('without a provider: Link provider instead', async () => {
    const { w } = await render([], all)
    expect(w.find('[data-test=find-chapters]').exists()).toBe(false)
    expect(w.find('[data-test=download-missing]').exists()).toBe(false)
    expect(w.find('[data-test=link-provider-tab]').exists()).toBe(true)
  })

  it('Find merges the chapters not downloaded, Clear drops them', async () => {
    const { w } = await render([source], all, [libraryChapter])
    expect(w.findAll('[data-test=chapters-table] tbody tr').length).toBe(1)
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    const rows = w.findAll('[data-test=chapters-table] tbody tr')
    expect(rows.map((r) => r.find('td[data-col=number]').text())).toEqual(['1', '2', '3', '4'])
    expect(w.findAll('[data-test=missing-row]').length).toBe(3)
    expect(w.findAll('[data-test=not-downloaded]').length).toBe(3)
    expect(rows[3]!.find('[data-test=download-chapter]').exists()).toBe(false)
    const external = rows[3]!.find('[data-test=unavailable]')
    expect(external.text()).toBe('external')
    expect(external.attributes('href')).toBe('https://x.test/4')
    await w.find('[data-test=clear-found]').trigger('click')
    await flushPromises()
    expect(w.findAll('[data-test=chapters-table] tbody tr').length).toBe(1)
    expect(w.find('[data-test=find-chapters]').exists()).toBe(true)
  })

  it('sorts the found chapters by the volumes of the library, not their site', async () => {
    const volumes = [1, 2, 0, 0]
    const site = providerList.map((c) => ({ ...c }))
    providerList.forEach((c, i) => Object.assign(c, { volume: 1, library_volume: volumes[i] }))
    const { w } = await render([source], all, [
      { ...libraryChapter, volume: 1 },
      {
        ...libraryChapter,
        volume: 2,
        in_file: true,
        packed: true,
        download: { ...libraryChapter.download, path: '/lib/Berserk/2.5.cbz', chapter: 2.5 }
      }
    ])
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    const cells = (col: string) =>
      w.findAll(`[data-test=chapters-table] tbody td[data-col=${col}]`).map((c) => c.text())
    expect(cells('number').map(parseFloat)).toEqual([1, 2, 2.5, 3, 4])
    providerList.splice(0, providerList.length, ...site)
    expect(cells('volume')).toEqual(['1', '2', '2', '', ''])
    // its bookmark shows it in the volumes tab
    const badge = w.findAll('[data-test=in-file]').pop()!
    expect(badge.attributes('title')).toContain('Only in the file of Vol. 2')
    await badge.trigger('click')
    await flushPromises()
    // opened on it, with the chapters table's details
    const row = w.get('[data-test=volume-chapter]')
    expect(row.get('[data-col=provider]').text()).toContain('MangaDex')
    expect(row.find('[data-test=chapter-info-button]').exists()).toBe(true)
    expect(row.find('[data-test=delete-chapter]').exists()).toBe(false)
    await row.get('[data-test=in-file]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=chapters-table]').exists()).toBe(true)
  })

  it('every downloaded chapter read: the All read pill finds the next, then reads it online or plans its download', async () => {
    const { w, open, router } = await render([source], all, [{ ...libraryChapter, reads: 1 }])
    expect(w.find('[data-test=read-next]').exists()).toBe(false)
    const pill = w.find('[data-test=all-read]')
    // folded at rest, the actions unfold on hover or focus (CSS); the label isn't a button
    expect(pill.find('.all-read-label').text()).toBe('All read')
    expect(pill.find('.all-read-label').classes()).not.toContain('opens')
    expect(pill.find('[data-test=folded-actions]').exists()).toBe(true)
    expect(pill.find('[data-test=find-next]').text()).toBe('Find next')
    expect(pill.find('[data-test=find-next]').classes()).not.toContain('opens')
    await pill.find('[data-test=find-next]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=find-next]').exists()).toBe(false)
    const read = w.find('[data-test=read-next-online]')
    expect(read.text()).toBe('Read chapter 2 online')
    expect(read.classes()).not.toContain('opens')
    const download = w.find('[data-test=download-next]')
    expect(download.text()).toBe('Download chapter 2')
    expect(download.classes()).toContain('opens')
    expect(download.attributes('title')).toBe('Download chapter 2 · Small: WebP 90 · CBZ')
    await download.trigger('click')
    expect(open.mock.lastCall![0]).toMatchObject({ title: 'Download chapter 2 of Berserk' })
    const planned = await open.mock.lastCall![0].run(false, {})
    expect(planned.plan!.detail).toMatchObject({ found: [{ number: 2 }] })
    const push = vi.spyOn(router, 'push').mockResolvedValue()
    await read.trigger('click')
    expect(push).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'read-online',
        query: expect.objectContaining({ chapter: '2' })
      })
    )
  })

  it('All read: Find next needs browse, Read online online, Download chapter N download', async () => {
    const reads = [{ ...libraryChapter, reads: 1 }]
    let { w } = await render([source], ['read', 'download'], reads)
    expect(w.find('[data-test=all-read]').exists()).toBe(false)
    ;({ w } = await render([source], ['read', 'browse'], reads))
    await w.find('[data-test=find-next]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=next-found]').exists()).toBe(true)
    expect(w.find('[data-test=read-next-online]').exists()).toBe(false)
    expect(w.find('[data-test=read-online]').exists()).toBe(false)
    ;({ w } = await render([source], ['read', 'browse', 'online'], reads))
    await w.find('[data-test=find-next]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=read-next-online]').exists()).toBe(true)
    expect(w.find('[data-test=download-next]').exists()).toBe(false)
  })

  it("a not downloaded row's download names its processing, so does its toast", async () => {
    const { w, posts } = await render([source], all, [libraryChapter])
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    const button = w.find('[data-test=missing-row] [data-test=download-chapter]')
    expect(button.attributes('title')).toBe('Download chapter 2 · Small: WebP 90 · CBZ')
    await button.trigger('click')
    await flushPromises()
    expect(posts.length).toBe(1)
    const { useToasts } = await import('@/stores/toasts')
    expect(useToasts().list.map((x) => x.text)).toContain(
      'Queued: Berserk: chapters 2-3 (2) · Small: WebP 90 · CBZ'
    )
  })

  it('Download selected queues one job of the ticked chapters', async () => {
    const { w, posts } = await render([source], all)
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    for (const r of w.findAll('[data-test=missing-row]').slice(0, 2))
      await r.find('[data-test=select-chapter]').trigger('change')
    await flushPromises()
    // what the download does, before it's queued: the tab row's badge stays beside the selection
    expect(w.find('[data-test=tab-actions] [data-test=download-processing-badge]').text()).toBe(
      'Small: WebP 90 · CBZ'
    )
    // library actions only for library chapters
    expect(w.find('[data-test=repack-selected]').exists()).toBe(false)
    await w.find('[data-test=download-selected]').trigger('click')
    await flushPromises()
    expect(posts).toEqual([
      {
        path: '/api/v1/downloads',
        body: {
          provider: 'mango-mangadex',
          manga_id: 'md1',
          chapter_refs: [
            { number: 2, title: 'Two', url: 'https://md/c/2' },
            { number: 3, title: 'Three', url: 'https://md/c/3' }
          ]
        }
      }
    ])
    expect(w.find('[data-test=selection-bar]').exists()).toBe(false)
  })

  // the bug: a repack whose original wasn't kept said "(not installed)"
  it("a repack without its original shows the chapter's provider", async () => {
    const repack = {
      id: 5,
      download: libraryChapter.download.path,
      kind: 'repack',
      steps: ['webp 90'],
      active: true,
      format: 'CBZ',
      size: 1,
      pages: 3,
      created: '2026-12-01T00:00:00Z'
    }
    const { w } = await render([source], all, [libraryChapter], [repack])
    expect(w.find('[data-test=chapter-provider]').text()).toBe('MangaDex')
  })

  // the bug: a not downloaded chapter's mark never reached the server
  it('a mixed selection: each action names how many it is for, marks cover both kinds', async () => {
    const gone = { ...libraryChapter, download: { ...libraryChapter.download, gone: true } }
    gone.download.path += '.gone'
    gone.download.chapter = 0.5
    const { w, posts } = await render([source], [...all, 'progress'], [libraryChapter, gone])
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    for (const b of w.findAll('[data-test=select-chapter]:not(:disabled)'))
      await b.trigger('change')
    await flushPromises()
    const text = (id: string) => w.find(`[data-test=${id}]`).text()
    expect(text('selection-bar')).toContain('5 selected')
    expect(text('download-selected')).toBe('Download selected (2)')
    expect(text('fetch-versions-selected')).toBe('Get versions (2)')
    expect(text('repack-selected')).toBe('Repack (1)')
    // and says which it leaves out, and why
    await w.find('[data-test=repack-selected]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=left-out]').text()).toBe(
      "Chapters 2-4 aren't downloaded: left out. Chapter 0.5's file is gone: left out."
    )
    // an unavailable one is only marked: the download leaves it out and says so
    await w.find('[data-test=download-selected]').trigger('click')
    await flushPromises()
    const { useToasts } = await import('@/stores/toasts')
    expect(useToasts().list.map((x) => x.text)).toContain(
      "Chapter 1 is already downloaded: left out. Chapter 0.5's file is gone: left out. Chapter 4 can't be downloaded from the provider: left out."
    )
    for (const b of w.findAll('[data-test=select-chapter]')) await b.trigger('change')
    await w.find('[data-test=mark-selected-read]').trigger('click')
    await flushPromises()
    expect(posts.find((p) => p.path.endsWith('/history/mark'))!.body).toMatchObject({
      library_manga: 7,
      provider: 'mango-mangadex',
      manga_id: 'md1'
    })
    // only downloaded ones: the site isn't asked
    await w.findAll('[data-test=mark-chapter]')[1]!.trigger('click')
    await flushPromises()
    expect(posts[posts.length - 1]!.body).not.toHaveProperty('provider')
  })

  it('Download all missing plans the missing ones with the format and processing, applied one job', async () => {
    const { w, open, posts } = await render([source], all, [libraryChapter])
    await w.find('[data-test=download-missing]').trigger('click')
    const spec = open.mock.lastCall![0]
    expect(spec).toMatchObject({
      title: 'Download the missing chapters of Berserk',
      verb: 'Download'
    })
    const planned = await spec.run(false, {})
    expect(posts).toEqual([])
    expect(planned.plan).toMatchObject({ kind: 'download-missing', nothing: false })
    expect(planned.plan!.warnings![0]).toContain('1 unavailable')
    expect(planned.plan!.detail).toMatchObject({
      from: 'mango-mangadex',
      folder: '/lib/Berserk',
      format: 'CBZ',
      found: [
        { number: 2, title: 'Two', url: 'https://md/c/2' },
        { number: 3, title: 'Three', url: 'https://md/c/3' }
      ]
    })
    const applied = await spec.run(true, {})
    expect(posts.length).toBe(1)
    expect((posts[0]!.body as { chapter_refs: unknown[] }).chapter_refs.length).toBe(2)
    expect(applied.result).toMatchObject({ summary: 'Queued: Berserk: chapters 2-3 (2)' })
    // only the ones ticked in the plan
    const third = (planned.plan!.detail as { found: { volume?: number }[] }).found[1]!
    spec.pick!.positions = [`v${third.volume ?? 0}:3`]
    await spec.run(true, {})
    expect((posts[1]!.body as { chapter_refs: unknown[] }).chapter_refs).toMatchObject([
      { number: 3 }
    ])
  })

  const listed = (gets: string[]) =>
    gets.filter((p) => p.endsWith('/v1/providers/mango-mangadex/chapters')).length

  it('a kept list shows the found rows on load, its cache in the tooltip, without asking the site', async () => {
    kept = true
    const { w, gets } = await render([source], all, [libraryChapter])
    expect(listed(gets)).toBe(0)
    expect(w.findAll('[data-test=missing-row]').length).toBe(3)
    const age = w.find('[data-test=found-age]')
    expect(age.text()).toMatch(/^listed \d+s ago$/)
    expect(age.attributes('title')).toMatch(/^Cached until .+ \(in 30m\) in the server's list/)
    await w.find('[data-test=refresh-found]').trigger('click')
    await flushPromises()
    expect(gets[gets.length - 1]).toBe('/api/v1/providers/mango-mangadex/chapters')
  })

  // the bug: listed with 2 next, 2 marked read since: the pill said nothing new
  it('a mark read moves the next found chapter, no new list', async () => {
    kept = true
    const { w, gets } = await render(
      [source],
      [...all, 'progress'],
      [{ ...libraryChapter, reads: 1 }]
    )
    const row = w.findAll('[data-test=missing-row]')[0]!
    await row.find('[data-test=mark-chapter]').trigger('click')
    await flushPromises()
    expect(listed(gets)).toBe(0)
    expect(w.find('[data-test=read-next-online]').text()).toBe('Read chapter 3 online')
  })

  it('Download all missing after Find reuses its list: one list, apply asks nothing', async () => {
    const { w, open, gets, posts } = await render([source], all, [libraryChapter])
    await w.find('[data-test=find-chapters]').trigger('click')
    await flushPromises()
    expect(listed(gets)).toBe(1)
    expect(w.find('[data-test=found-age]').text()).toMatch(/^listed \d+s ago$/)
    await w.find('[data-test=download-missing]').trigger('click')
    const spec = open.mock.lastCall![0]
    await spec.run(false, {})
    expect(listed(gets)).toBe(1)
    const before = gets.length
    await spec.run(true, {})
    expect(gets.length).toBe(before)
    expect(posts.length).toBe(1)
  })

  it('Download all missing without Find lists once and shows the found rows; after 30 minutes it lists again', async () => {
    vi.useFakeTimers({ toFake: ['Date'] })
    try {
      const { w, open, gets } = await render([source], all, [libraryChapter])
      await w.find('[data-test=download-missing]').trigger('click')
      await open.mock.lastCall![0].run(false, {})
      await flushPromises()
      expect(listed(gets)).toBe(1)
      expect(w.findAll('[data-test=missing-row]').length).toBe(3)
      vi.setSystemTime(Date.now() + 29 * 60_000)
      await w.find('[data-test=download-missing]').trigger('click')
      await open.mock.lastCall![0].run(false, {})
      expect(listed(gets)).toBe(1)
      vi.setSystemTime(Date.now() + 2 * 60_000)
      await w.find('[data-test=download-missing]').trigger('click')
      await open.mock.lastCall![0].run(false, {})
      await flushPromises()
      expect(listed(gets)).toBe(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it('the selection is one bar, out of the tabs, above no table', async () => {
    const { w } = await render([source], all, [libraryChapter])
    await w.find('[data-test=chapters-table] [data-test=select-chapter]').trigger('change')
    expect(w.findAll('[data-test=selection-bar]').length).toBe(1)
    expect(w.find('ul.nav-tabs [data-test=selection-bar]').exists()).toBe(false)
    expect(w.find('section [data-test=selection-bar]').exists()).toBe(false)
  })
})

const ch = (n: number) => ({
  download: {
    path: `/lib/Berserk/${n}.cbz`,
    provider: 'mango-mangadex',
    manga_id: 'md1',
    manga_title: 'Berserk',
    volume: 0,
    chapter: n,
    chapter_title: `Ch ${n}`,
    format: 'CBZ',
    page_format: 'mixed',
    pages: 2,
    downloaded: '2026-12-01T10:00:00Z'
  },
  reads: 0
})
let ids = 0
const ver = (n: number, active = false) => ({
  id: ++ids,
  download: `/lib/Berserk/${n}.cbz`,
  file: active ? undefined : `${n}-${ids}.cbz`,
  kind: active ? 'original' : 'provider',
  provider: 'mango-mangadex',
  format: 'CBZ',
  page_format: 'webp',
  size: 10,
  created: '2026-12-01T10:00:00Z',
  active: active || undefined
})

describe('LibraryMangaView versions tree', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  // chapter 1 has one other version, chapter 2 three, chapter 3 none
  const data = () => ({
    chapters: [ch(1), ch(2), ch(3)],
    versions: [ver(1, true), ver(1), ver(2, true), ver(2), ver(2), ver(2)]
  })
  const shown = (w: Awaited<ReturnType<typeof render>>['w']) =>
    w
      .findAll('[data-test=version-row]')
      .filter((r) => (r.element as HTMLElement).style.display !== 'none').length

  it('collapsed by default, the count on the chapter row says they are there', async () => {
    const { w } = await render([source], ['read'], data().chapters, data().versions)
    const toggles = w.findAll('[data-test=version-toggle]')
    expect(toggles.map((t) => t.find('[data-test=version-count]').text())).toEqual([
      '+1 version',
      '+3 versions'
    ])
    expect(toggles.map((t) => t.attributes('aria-expanded'))).toEqual(['false', 'false'])
    expect(w.findAll('[data-test=version-row]')).toHaveLength(4)
    expect(shown(w)).toBe(0)
    // every version controlled by its chapter's toggle exists
    for (const id of toggles[1]!.attributes('aria-controls')!.split(' '))
      expect(document.getElementById(id)).not.toBeNull()
  })

  it("a toggle opens its chapter's branches (├ … └), kept in the URL, and closes them", async () => {
    const { w, router } = await render([source], ['read'], data().chapters, data().versions)
    await w.findAll('[data-test=version-toggle]')[1]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.versions).toBe('2')
    expect(shown(w)).toBe(3)
    const group = w.findAll('tbody')[1]!
    expect(group.classes()).toContain('versions-open')
    expect(group.find('.tree-root').exists()).toBe(true)
    expect(group.findAll('td.tree-branch').map((b) => b.classes().includes('tree-last'))).toEqual([
      false,
      false,
      true
    ])
    expect(group.find('[data-test=version-toggle]').attributes('aria-expanded')).toBe('true')
    expect(w.findAll('tbody')[0]!.classes()).not.toContain('versions-open')
    await group.find('[data-test=version-toggle]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.versions).toBeUndefined()
    expect(shown(w)).toBe(0)
  })

  it('expand all, collapse all', async () => {
    const { w, router } = await render([source], ['read'], data().chapters, data().versions)
    const all = w.find('[data-test=versions-all]')
    expect(all.text()).toBe('Expand all')
    await all.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.versions).toBe('all')
    expect(shown(w)).toBe(4)
    expect(all.text()).toBe('Collapse all')
    // closing one leaves the other open
    await w.findAll('[data-test=version-toggle]')[0]!.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.versions).toBe('2')
    expect(w.find('[data-test=versions-all]').text()).toBe('Expand all')
    await w.find('[data-test=versions-all]').trigger('click')
    await flushPromises()
    expect(shown(w)).toBe(4)
    await w.find('[data-test=versions-all]').trigger('click')
    await flushPromises()
    expect(shown(w)).toBe(0)
  })

  it("a chapter's size with its other versions in parentheses", async () => {
    const chapters = data().chapters.map((c) => ({ ...c, download: { ...c.download, size: 10 } }))
    const { w } = await render([source], ['read'], chapters, data().versions)
    expect(w.findAll('[data-test=chapter-size]').map((c) => c.text())).toEqual([
      '10 B (20 B)',
      '10 B (40 B)',
      '10 B'
    ])
    expect(w.find('[data-test=chapter-size] span').attributes('title')).toBe(
      '10 B in use; 20 B with its 1 other version'
    )
  })

  it('a chapter whose file is gone: greyed, its badge, Use version ▸ opens the takeover plan; no read or save', async () => {
    const chapters = [
      { ...ch(1), download: { ...ch(1).download, gone: '2026-12-19T10:00:00Z' } },
      ch(2)
    ]
    const { w, open } = await render([source], ['read', 'manage'], chapters, data().versions)
    const rows = w.findAll('tbody > tr:first-child')
    expect(rows[0]!.attributes('data-test')).toBe('gone-row')
    expect(rows[0]!.classes()).toContain('text-secondary')
    expect(rows[1]!.classes()).not.toContain('text-secondary')
    expect(rows[0]!.find('[data-test=file-gone]').text()).toBe('file gone')
    expect(rows[1]!.find('[data-test=file-gone]').exists()).toBe(false)
    expect(rows[0]!.find('[data-test=read-chapter]').attributes('disabled')).toBeDefined()
    expect(rows[0]!.find('[data-test=save-chapter]').exists()).toBe(false)
    expect(rows[0]!.find('td a').exists()).toBe(false)
    const use = rows[0]!.find('[data-test=use-version]')
    expect(use.text()).toBe('Use version')
    expect(use.classes()).toContain('opens')
    await use.trigger('click')
    expect(open).toHaveBeenCalledWith(
      expect.objectContaining({
        title: 'Use a version of chapter 1',
        choice: { manga: 7, chapter: '/lib/Berserk/1.cbz' }
      })
    )
    expect(rows[1]!.find('[data-test=use-version]').exists()).toBe(false)
  })

  it('no versions: no toggle, no expand all', async () => {
    const { w } = await render([source], ['read'], [ch(3)])
    expect(w.find('[data-test=version-toggle]').exists()).toBe(false)
    expect(w.find('[data-test=versions-all]').exists()).toBe(false)
  })
})

describe("LibraryMangaView chapter columns (the library list's module)", () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })
  const read = (n: number) => ({ ...ch(n), reads: 1 })
  type W = Awaited<ReturnType<typeof render>>['w']
  const heads = (w: W) =>
    w
      .findAll('[data-test=chapters-table] thead th')
      .map(
        (th) =>
          th.text() || (th.find('i[title]').exists() ? th.find('i[title]').attributes('title') : '')
      )
  const cells = (r: ReturnType<W['find']>) =>
    r.findAll('td[data-col]').map((td) => td.attributes('data-col'))
  const numbers = (w: W) =>
    w
      .findAll('[data-test=chapters-table] tbody > tr:first-child td[data-col=number]')
      .map((td) => td.text())
  const allIDs = [
    'volume',
    'number',
    'title',
    'provider',
    'format',
    'size',
    'downloaded',
    'read',
    'pages',
    'versions',
    'last_read',
    'file'
  ]

  it("today's columns by default, the row tools last and not in the columns menu", async () => {
    const { w } = await render([source], ['read', 'progress'], [ch(1)])
    expect(heads(w)).toEqual([
      '',
      '#',
      'Title',
      'Provider',
      'Format',
      'Size',
      'Downloaded',
      'Read',
      ''
    ])
    const row = w.find('[data-test=chapters-table] tbody tr')
    expect(cells(row)).toEqual([
      'number',
      'title',
      'provider',
      'format',
      'size',
      'downloaded',
      'read'
    ])
    expect(row.findAll('td.row-tools')).toHaveLength(4)
    expect(w.find('[data-test=tools-head]').attributes('colspan')).toBe('4')
    // the tools shrink to their buttons, the spare width is Title's
    expect(w.find('[data-test=tools-head]').classes()).toContain('col-fit')
    expect(w.find('[data-test=tools-info]').classes()).toContain('row-tools')
    // responsive defaults: phones keep #, Title and read
    expect(w.findAll('[data-test=chapters-table] thead th.d-none').length).toBe(4)
    await w.find('[data-test=columns]').trigger('click')
    const menu = w.findAll('[data-test^=column-]')
    expect(menu.map((m) => m.attributes('data-test'))).toEqual(allIDs.map((id) => `column-${id}`))
    expect(
      menu.filter((m) => m.find('input').attributes('disabled') !== undefined).map((m) => m.text())
    ).toEqual(['#', 'Title'])
    expect(menu.filter((m) => (m.find('input').element as HTMLInputElement).checked)).toHaveLength(
      7
    )
  })

  it("the user's saved layout: order, hidden, shown and widths, version rows in the same columns", async () => {
    const order = [
      'number',
      'title',
      'size',
      'volume',
      'provider',
      'format',
      'downloaded',
      'read',
      'pages',
      'versions',
      'last_read',
      'file'
    ]
    const { w } = await render([source], ['read'], [ch(1)], [ver(1, true), ver(1)], 'Berserk', {
      order,
      hidden: ['provider'],
      shown: ['volume', 'pages', 'versions'],
      widths: { title: 300 }
    })
    const shown = [
      'number',
      'title',
      'size',
      'volume',
      'format',
      'downloaded',
      'read',
      'pages',
      'versions'
    ]
    expect(cells(w.find('[data-test=chapters-table] tbody tr'))).toEqual(shown)
    expect(w.find('[data-test=chapters-table] tbody tr td[data-col=pages]').text()).toBe('2')
    expect(w.find('[data-test=chapters-table] tbody tr td[data-col=versions]').text()).toBe('1')
    expect(cells(w.find('[data-test=version-row]'))).toEqual(shown)
    expect(w.find('[data-test=version-row] td[data-col=number]').classes()).toContain('tree-branch')
    const title = w.find('[data-test=sort-title]').element.closest('th')!
    expect(title.style.width).toBe('300px')
  })

  it('hiding a column and dragging a width are saved for the user', async () => {
    HTMLElement.prototype.setPointerCapture ??= () => {}
    const inVolume2 = { ...ch(1), volume: 2 }
    const { w, puts } = await render([source], ['read'], [inVolume2])
    expect(cells(w.find('[data-test=chapters-table] tbody tr'))[0]).toBe('volume')
    await w.find('[data-test=columns]').trigger('click')
    const vol = w.find('[data-test=column-volume] input')
    ;(vol.element as HTMLInputElement).checked = false
    await vol.trigger('change')
    expect(cells(w.find('[data-test=chapters-table] tbody tr'))).not.toContain('volume')
    const edge = w
      .find('[data-test=sort-title]')
      .element.closest('th')!
      .querySelector('.col-resize')!
    edge.dispatchEvent(new MouseEvent('pointerdown', { clientX: 100, bubbles: true }))
    edge.dispatchEvent(new MouseEvent('pointermove', { clientX: 280 }))
    edge.dispatchEvent(new MouseEvent('pointerup', {}))
    await flushPromises()
    expect(w.find('[data-test=sort-title]').element.closest('th')!.style.width).toBe('180px')
    await new Promise((r) => setTimeout(r, 600))
    await flushPromises()
    expect(puts).toEqual([
      {
        path: '/api/v1/me/ui/columns.chapters',
        body: { value: { order: [], hidden: ['volume'], shown: [], widths: { title: 180 } } }
      }
    ])
  })

  it("sorts and filters with the headers' controls", async () => {
    const { w, router } = await render([source], ['read'], [ch(1), read(2), ch(3)])
    expect(numbers(w)).toEqual(['1', '2', '3'])
    await w.find('[data-test=sort-number]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query['ch.sort']).toBe('-number')
    expect(numbers(w)).toEqual(['3', '2', '1'])
    await w.find('[data-test=filter-read]').trigger('click')
    await w.find('[data-test=filter-value-read]').trigger('click')
    await flushPromises()
    expect(numbers(w)).toEqual(['3', '1'])
  })

  it('selection: a tick per chapter, the header ticks them all from none', async () => {
    const { w } = await render([source], ['read', 'progress'], [ch(1), ch(2)])
    await w.find('[data-test=select-chapter]').trigger('change')
    expect(w.find('[data-test=selection-bar]').text()).toContain('1 selected')
    expect(w.findAll('[data-test=chapters-table] tbody tr.table-active')).toHaveLength(1)
    const all = w.find('[data-test=chapters-table] thead input[type=checkbox]')
    await all.trigger('change')
    expect(w.find('[data-test=selection-bar]').exists()).toBe(false)
    await all.trigger('change')
    expect(w.findAll('[data-test=chapters-table] tbody tr.table-active')).toHaveLength(2)
  })

  it('the tools stay when every other column is hidden', async () => {
    const { w } = await render([source], ['read'], [ch(1)], [], 'Berserk', { hidden: allIDs })
    const row = w.find('[data-test=chapters-table] tbody tr')
    expect(cells(row)).toEqual(['number', 'title'])
    expect(row.findAll('td.row-tools')).toHaveLength(4)
    expect(row.find('[data-test=read-chapter]').exists()).toBe(true)
  })
})
