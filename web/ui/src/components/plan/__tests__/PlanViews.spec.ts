import { beforeEach, describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import PlanDialog from '@/components/PlanDialog.vue'
import { usePlan } from '@/stores/plan'
import type { ChangeResponse } from '@/api/schemas'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: { template: '<div/>' } },
    { path: '/library/:id', name: 'library-manga', component: { template: '<div/>' } },
    {
      path: '/providers/:provider/:manga',
      name: 'provider-manga',
      component: { template: '<div/>' }
    },
    { path: '/config', name: 'config', component: { template: '<div/>' } }
  ]
})

const manga = (ID: number, Title: string) => ({
  ID,
  Title,
  Parent: '/lib/mango-mangadex',
  Dir: Title,
  Chapters: 3,
  Sources: [{ Provider: 'mango-mangadex', MangaID: 'b', Title }]
})
const version = (id: number, kind: string, extra = {}) => ({
  id,
  download: '/lib/Berserk/1.cbz',
  kind,
  format: 'CBZ',
  size: 1,
  created: '2026-12-13T00:00:00Z',
  ...extra
})
const fill = {
  provider: 'p',
  manga_id: 'b',
  manga_title: 'Berserk',
  folder: 'mango-mangadex/Berserk',
  from: 'mango-weebcentral',
  from_manga_title: 'Astro Baby',
  found: [{ number: 1, title: 'Couper', from_title: 'Chapter 1' }],
  not_found: [{ number: 2, title: '' }],
  downloaded: [],
  lines: ['get chapter 1']
}

async function show(kind: string, detail: unknown) {
  const p = usePlan()
  await p.open({
    title: kind,
    verb: 'Go',
    run: async (): Promise<ChangeResponse> => ({
      applied: false,
      plan: { kind, lines: ['plain text line'], hash: 'h', detail }
    })
  })
  const w = mount(PlanDialog, { global: { plugins: [router] } })
  // the view, never the lines
  expect(w.find('[data-test=plan-lines]').exists()).toBe(false)
  expect(w.text()).not.toContain('plain text line')
  return w
}

describe('plan views', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('cover: both covers, where each file goes', async () => {
    const cv = {
      id: 2,
      source: 'al',
      file: 'al-abc.png',
      hash: 'h2',
      size: 1,
      added: '2026-12-13T00:00:00Z'
    }
    const w = await show('cover', {
      manga: 1,
      title: 'Berserk',
      cover: cv,
      file: 'cover.png',
      old: { ...cv, id: 1, source: 'file', file: 'file-def.jpg' },
      old_file: 'cover.jpg'
    })
    expect(w.find('[data-test=cover-plan-old]').text()).toContain('.covers/file-def.jpg')
    expect(w.find('[data-test=cover-plan-new]').text()).toMatch(/\.covers\/al-abc\.png.*cover\.png/)
    expect(w.findAll('img').length).toBe(2)
  })

  it('repack: steps as badges, pages, active, the original', async () => {
    const w = await show('repack', {
      manga: 1,
      title: 'Berserk',
      split: true,
      webp: true,
      keep_original: true,
      chapters: [
        {
          chapter: 1,
          path: 'p/Berserk/1.cbz',
          target: 'p/Berserk/1.cbz',
          format: 'CBZ',
          to: 'CBZ',
          pages: 20,
          pages_after: 22,
          removed: [3],
          spreads: 3,
          right_to_left: true,
          webp: true
        },
        {
          chapter: 2,
          path: 'p/Berserk/2.cbz',
          format: 'CBZ',
          to: 'CBZ',
          pages: 10,
          pages_after: 10,
          nothing: true
        }
      ]
    })
    expect(w.find('[data-test=plan-counts]').text()).toContain(
      '1 chapter repacked · 1 unchanged · originals kept in .versions/'
    )
    expect(w.findAll('[data-test=repack-step]').map((b) => b.text())).toEqual([
      'removes page 3',
      'splits 3 spreads right to left',
      'WebP 90'
    ])
    expect(w.find('[data-test=repack-row]').text()).toContain('20 → 22 pages')
    expect(w.find('[data-test=repack-row]').text()).toContain('active')
    expect(w.find('[data-test=repack-plan-disk]').exists()).toBe(true)
  })

  it('repack to PDF: a read-only badge and why', async () => {
    const w = await show('repack', {
      manga: 1,
      title: 'Berserk',
      format: 'PDF',
      chapters: [
        {
          chapter: 1,
          path: 'p/Berserk/1.cbz',
          target: 'p/Berserk/1.pdf',
          format: 'CBZ',
          to: 'PDF',
          pages: 20,
          pages_after: 20,
          no_comic_info: true,
          no_pages: true
        }
      ]
    })
    expect(w.find('[data-test=repack-read-only]').text()).toBe('read only')
    await w.find('[data-test=repack-row] button').trigger('click')
    expect(w.find('[data-test=plan-row-detail]').text()).toContain(
      "can't be repacked again or compared"
    )
  })

  it('version: the version it gets, the one it has, the file', async () => {
    const w = await show('version', {
      manga: 1,
      title: 'Berserk',
      chapter: 1,
      path: 'p/Berserk/1.cbz',
      target: 'p/Berserk/1.cbz',
      version: version(2, 'repack', { steps: ['webp 90'] }),
      active: version(1, 'original')
    })
    expect(w.text()).toContain('Processed: webp 90')
    expect(w.text()).toContain('Original')
    expect(w.find('[data-test=file-chip]').text()).toBe('1.cbz')
  })

  it('add: folder, bindings, watch, processing', async () => {
    const w = await show('add', {
      Title: 'Berserk',
      Path: '/lib/p/Berserk',
      Folder: 'p/Berserk',
      Bindings: [{ source: 'al', id: '30002', default: true }],
      Provider: 'p',
      SourceOf: null,
      Watch: 'paused',
      WatchID: 0,
      Processing: { webp: true },
      Download: 'all'
    })
    expect(w.find('[data-test=add-plan]').text()).toContain('p/Berserk')
    expect(w.text()).toContain('watch, paused')
    expect(w.text()).toContain('WebP 90')
    expect(w.text()).toContain('all')
  })

  it('move, delete, merge, forget: rows with the manga', async () => {
    const marker = {
      provider: 'mango-weebcentral',
      manga: { title: 'Berserk', id: 'x' },
      metadata_ids: null
    }
    let w = await show('move', {
      Manga: manga(1, 'Berserk'),
      Provider: { id: 'mango-weebcentral' },
      To: { title: 'Berserk', id: 'x' },
      HasSource: false,
      Full: true,
      Title: 'Berserk (2)',
      NameFromMetadata: false,
      From: '/lib/a/Berserk',
      Dir: '/lib/b/Berserk',
      Root: '/lib',
      ProviderDirName: '',
      Marker: marker,
      Old: null,
      Watch: { id: 1, provider: 'p', title: 'B' },
      Watched: null,
      Bindings: null
    })
    expect(w.text()).not.toContain('source only')
    expect(w.findAll('[data-test=file-chip]').map((c) => c.text())).toEqual([
      'a/Berserk',
      'b/Berserk'
    ])
    expect(w.text()).toContain('re-linked')
    w = await show('delete', {
      Manga: manga(1, 'Berserk'),
      Download: null,
      Missing: false,
      Chapters: 3
    })
    expect(w.text()).toContain('3 chapters to the trash')
    w = await show('delete', {
      Manga: manga(1, 'Berserk'),
      Download: null,
      Missing: false,
      Chapters: 3,
      Versions: [version(5, 'repack')]
    })
    expect(w.find('[data-test=delete-manga-versions]').text()).toContain('1 other version')
    w = await show('merge', {
      Keep: manga(1, 'Berserk'),
      Other: manga(2, 'Berserk (2)'),
      Moves: [{ From: '/x/2.cbz', To: '/y/2.cbz' }],
      Trashed: ['/x/1.cbz']
    })
    expect(w.find('[data-test=plan-counts]').text()).toBe(
      '1 chapter file moved in · 1 to the trash (it has them)'
    )
    w = await show('forget', [manga(1, 'Berserk')])
    expect(w.text()).toContain('forgotten')
  })

  it('delete of a chapter with versions: the takeover line, another pick plans again', async () => {
    const dl = {
      Path: '/lib/Berserk/1.cbz',
      Provider: 'p',
      Chapter: 1,
      ChapterTitle: '',
      Format: 'CBZ'
    }
    const a = version(5, 'provider', { file: '1-aa.zip', format: 'ZIP', provider: 'q' })
    const b = version(6, 'repack', { file: '1-bb.cbz', steps: ['split spreads'] })
    const bodies: unknown[] = []
    const body = { manga: 1, chapter: dl.Path }
    const p = usePlan()
    await p.open({
      title: 'delete',
      verb: 'Delete',
      choice: body,
      run: async (): Promise<ChangeResponse> => {
        const b2 = body as { version?: number; all_versions?: boolean }
        bodies.push({ ...b2 })
        const detail = {
          Manga: manga(1, 'Berserk'),
          Download: dl,
          Missing: false,
          Chapters: 3,
          Versions: [a, b],
          TakesOver: b2.all_versions ? null : b2.version === 5 ? a : b,
          Picked: !!b2.version,
          AllVersions: !!b2.all_versions
        }
        return { applied: false, plan: { kind: 'delete', lines: [], hash: 'h', detail } }
      }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=delete-takeover]').text()).toContain('.versions/1-bb.cbz')
    expect(w.find('[data-test=delete-stays]').exists()).toBe(true)
    expect(w.find('[data-test=delete-takeover-why]').text()).toContain('most recently made')
    const box = (v: string) => w.find<HTMLInputElement>(`[data-test=delete-takeover-${v}]`)
    expect(box('6').element.checked).toBe(true)
    await box('5').setValue()
    await flushPromises()
    expect(bodies[bodies.length - 1]).toEqual({
      manga: 1,
      chapter: dl.Path,
      version: 5,
      all_versions: false
    })
    expect(w.find('[data-test=delete-takeover]').text()).toContain('.versions/1-aa.zip')
    expect(w.find('[data-test=delete-takeover-why]').exists()).toBe(false)
    await box('all').setValue()
    await flushPromises()
    expect(bodies[bodies.length - 1]).toEqual({
      manga: 1,
      chapter: dl.Path,
      version: 0,
      all_versions: true
    })
    expect(w.text()).toContain('chapter 1 to the trash')
    expect(w.text()).toContain('Also deletes')
  })

  it('bind: old → new id, primary, marker', async () => {
    const w = await show('bind', {
      provider: 'p',
      manga_id: 'b',
      source: 'al',
      id: '2',
      previous: '1',
      title: 'Berserk',
      primary: true,
      was_primary: 'mu',
      marker: 'p/Berserk/.libmangal.json'
    })
    expect(w.find('[data-test=bind-plan]').text()).toContain('“Berserk”')
    expect(w.text()).toContain('p/Berserk/.libmangal.json')
  })

  it("fill and version fetch: chapter → the provider's, by name", async () => {
    const w = await show('version-fetch', fill)
    const cells = w.find('[data-test=fetch-row]').findAll('td')
    expect(cells.map((c) => c.text())).toEqual(['1', 'Couper', '', 'Chapter 1', 'as a version'])
    expect(w.find('[data-test=fetch-row]').text()).toContain('as a version')
    expect(w.find('[data-test=plan-counts]').text()).toBe('1 to get · 1 not there')
  })

  it("rename: the Rename dialog's folder rows, kept and removed", async () => {
    const folder = {
      from: 'p/Berserk',
      to: 'p/Berserk (1989)',
      renamed: true,
      metadata_code: 'al',
      metadata_id: '30002',
      chapters: [{ from: 'Chapter 1.cbz', to: 'Ch. 1.cbz' }]
    }
    const w = await show('rename', {
      root: '/lib',
      renames: [],
      folders: [folder],
      untitled: 2,
      gone: ['old-p']
    })
    expect(w.find('[data-test=folder-summary]').text()).toContain('1 renamed')
    expect(w.find('[data-test=folder-row]').text()).toContain('Berserk → Berserk (1989)')
    expect(w.find('[data-test=folder-detail]').text()).toContain('Ch. 1.cbz')
    expect(w.text()).toContain('2 chapter files kept')
    expect(w.findAll('[data-test=file-chip]').some((c) => c.text() === 'old-p')).toBe(true)
  })

  it('retitle: the names side by side, picked per chapter or a whole side', async () => {
    const dl = (n: number, t: string) => ({
      Path: `/lib/p/B/${n}.cbz`,
      Chapter: n,
      ChapterTitle: t
    })
    const w = await show('retitle', {
      provider: { id: 'p', name: 'P' },
      from: { title: 'Berserk', id: 'b' },
      plan: {
        Manga: { ID: 1, Title: 'Berserk' },
        Retitles: [
          {
            Download: dl(1, ''),
            Title: 'Black Swordsman',
            To: '/lib/p/B/1 Black Swordsman.cbz',
            ComicInfo: true,
            Skip: ''
          },
          {
            Download: dl(2, 'x'),
            Title: 'Brand',
            To: '/lib/p/B/2.cbz',
            ComicInfo: false,
            Skip: 'a file of that name exists'
          }
        ],
        Kept: [
          { Download: dl(4, 'Guts'), Title: 'Guts', Number: false },
          { Download: dl(5, 'Casca'), Title: 'Chapter 5', Number: true }
        ],
        Unmatched: [{ Chapter: 3, ChapterTitle: 'y' }]
      }
    })
    expect(w.find('[data-test=plan-counts]').text()).toBe(
      '1 chapter retitled · 2 stay · 1 skipped · 1 without a title there'
    )
    const rows = w.findAll('[data-test=retitle-row]')
    expect(rows.map((r) => r.find('.badge').text())).toEqual([
      'new title',
      'skipped',
      'no title there',
      'stays',
      'stays'
    ])
    expect(rows[1]!.text()).toContain('a file of that name exists')
    expect(rows[0]!.text()).not.toContain('.cbz')
    await w.find('#retitle-files').setValue(true)
    expect(rows[0]!.text()).toContain('1 Black Swordsman.cbz')
    // nothing to pick without the dialog's own plan
    expect(w.findAll('input[type=radio]')).toHaveLength(0)
  })

  it('origin, id-lookup, upgrade: chapters as ranges, sites, kinds', async () => {
    let w = await show('origin', {
      manga: 1,
      provider: 'p',
      manga_id: 'x1',
      title: 'Other',
      paths: [],
      ranges: '1-2',
      already: '3',
      was: { x0: '2' }
    })
    expect(w.find('[data-test=origin-row]').text()).toMatch(/Gets it\s*chapters 1-2/)
    expect(w.text()).toContain('x0')
    w = await show('id-lookup', {
      chapters: 3,
      providers: [
        { provider: 'p', chapters: 3, mangas: 1 },
        { provider: 'q', chapters: 2, mangas: 1, cant_look_up: 'not_installed' }
      ]
    })
    expect(w.findAll('[data-test=id-lookup-row]')[1]!.text()).toContain('skipped: not installed')
    w = await show('upgrade', {
      schema: 3,
      kinds: [{ kind: 'source', what: 'provider manga', chapters: 4, mangas: 1 }],
      mangas: [
        {
          id: 1,
          title: 'Berserk',
          kinds: [{ kind: 'source', what: 'provider manga', chapters: 4, ranges: '1-4' }]
        }
      ],
      up_to_date: 2
    })
    expect(w.find('[data-test=plan-counts]').text()).toBe('1 manga · 2 up to date')
    expect(w.find('[data-test=upgrade-plan-row]').text()).toContain('source 4')
  })

  it('backups, migrate, sources, dismiss-pick', async () => {
    let w = await show('backups', {
      backups: [
        {
          Manga: { ID: 1, Title: 'Berserk' },
          AniList: '30002',
          Fill: { kt: '8' },
          Conflicts: [{ Code: 'mal', Old: ['1'], New: '2' }],
          NoKitsu: false,
          NoMAL: false,
          Disagree: null,
          Pick: null,
          Failed: null
        }
      ],
      fill: 1,
      conflicts: 1,
      to_set: 1
    })
    expect(w.find('[data-test=backups-row]').text()).toContain('1 differ')
    w = await show('migrate', {
      old_ids: [
        {
          Old: 'mangadex',
          New: 'mango-mangadex',
          Name: 'MangaDex',
          Sources: 2,
          Downloads: 5,
          Reads: 0,
          Watches: 1,
          WatchRuns: 0,
          Bindings: 0,
          Tracking: 0,
          Cache: 9
        }
      ],
      markers: [{ Dir: 'p/Berserk', Old: 'mangadex', New: 'mango-mangadex' }],
      tags: []
    })
    expect(w.find('[data-test=migrate-id]').text()).toContain('2 library mangas')
    expect(w.find('[data-test=migrate-id]').text()).toContain('9 cache entries')
    w = await show('sources', {
      results: [
        {
          manga: 1,
          title: 'Berserk',
          anilist: '30002',
          provider: 'mango-mangadex',
          to: { title: 'Berserk', id: 'm1' },
          folder: 'mango-mangadex/Berserk'
        },
        { manga: 2, title: 'Gantz', anilist: '1', elsewhere: 'q' }
      ],
      linked: 1,
      picks: 0,
      none: 0,
      failed: 0,
      elsewhere: 1
    })
    expect(w.find('[data-test=plan-counts]').text()).toBe(
      "1 linked · 1 in another provider's folder"
    )
    expect(w.findAll('[data-test=sources-row]')[1]!.text()).toContain("another provider's folder")
    w = await show('dismiss-pick', {
      manga: 1,
      source: 'kt',
      candidates: [{ id: '8', from: 'kitsu' }],
      found: '2026-12-13T00:00:00Z',
      title: 'Berserk'
    })
    expect(w.text()).toContain('nothing bound')
  })

  it("health-fix: the inner change's view, or the watch", async () => {
    let w = await show('health-fix', {
      key: 'M1',
      kind: 'forget',
      plan: ['forget 1'],
      applied: false,
      change: 'forget',
      detail: [manga(1, 'Berserk')]
    })
    expect(w.findAll('[data-test=plan-row]').length).toBe(1)
    expect(w.text()).toContain('forgotten')
    w = await show('health-fix', {
      key: 'W1',
      kind: 'hold',
      plan: ['put on hold'],
      applied: false,
      watch: { id: 3, title: 'Berserk', provider: 'p', mark: 'finished' }
    })
    expect(w.find('[data-test=health-fix-watch]').text()).toContain('on hold: finished')
  })
})

describe('change source: the outcome and its reasons', () => {
  beforeEach(() => setActivePinia(createPinia()))
  const marker = {
    provider: 'mango-mangaplus',
    manga: { title: 'Claymore', id: '100' },
    metadata_ids: null
  }
  const move = (extra: object) => ({
    Manga: manga(1, 'Claymore'),
    Provider: { id: 'mango-mangaplus' },
    To: { title: 'Claymore', id: '100' },
    HasSource: false,
    Full: true,
    Title: 'Claymore',
    NameFromMetadata: true,
    Root: '/lib',
    ProviderDirName: '',
    Marker: marker,
    Old: null,
    Watch: null,
    Watched: null,
    Bindings: null,
    ...extra
  })
  const allow = async (scopes: string[]) => {
    const { useStatus } = await import('@/stores/status')
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes,
      admin: scopes.includes('admin'),
      hide_unavailable: true
    }
  }

  it('named from the metadata: provider folder and name reasons, each with a Change button', async () => {
    await allow(['read', 'manage', 'admin'])
    const w = await show(
      'move',
      move({
        From: '/lib/mango-mangadex/Claymore (2001) [alid-30583]',
        Dir: '/lib/mango-mangaplus/Claymore (2001) [alid-30583]',
        Outcome: {
          dir: '/lib/mango-mangaplus/Claymore (2001) [alid-30583]',
          title: 'Claymore',
          provider_dir: 'mango-mangaplus',
          metadata: { raw: '30583', source: 1, code: 'al' },
          reasons: [
            { code: 'provider_dir', key: 'download.provider.create_dir' },
            { code: 'provider_name', key: 'download.provider.name_template' },
            { code: 'name_metadata', key: 'download.manga.name_template' }
          ]
        }
      })
    )
    expect(w.find('[data-test=reason-provider_dir]').text()).toContain('mango-mangaplus')
    expect(w.find('[data-test=reason-name_metadata]').text()).toContain('30583')
    expect(w.findAll('[data-test=outcome-change]').map((a) => a.attributes('href'))).toEqual([
      '/config?q=download.provider.create_dir',
      '/config?q=download.provider.name_template',
      '/config?q=download.manga.name_template'
    ])
    expect(w.find('[data-test=bind-first]').exists()).toBe(false)
  })

  it('named from the provider title: the fallback reason and Bind metadata first', async () => {
    await allow(['read', 'manage', 'admin'])
    const w = await show(
      'move',
      move({
        Title: 'Chainsaw Man (Official Colored)',
        From: '/lib/mango-mangaplus/Chainsaw Man',
        Dir: '/lib/mango-mangadex/Chainsaw Man (Official Colored)',
        NameFromMetadata: false,
        Outcome: {
          dir: '/lib/mango-mangadex/Chainsaw Man (Official Colored)',
          title: 'Chainsaw Man (Official Colored)',
          provider_dir: 'mango-mangadex',
          reasons: [
            { code: 'provider_dir', key: 'download.provider.create_dir' },
            { code: 'provider_name', key: 'download.provider.name_template' },
            { code: 'name_fallback', key: 'download.manga.name_template_fallback' }
          ]
        }
      })
    )
    expect(w.find('[data-test=reason-name_fallback]').text()).toContain(
      "No metadata bound: named from the provider's title"
    )
    expect(w.text()).toContain('Chainsaw Man (Official Colored)')
    await w.find('[data-test=bind-first]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.query.bind).toBe('1')
    expect(usePlan().step).toBe('idle')
  })

  it('provider folders off: the folder stays, no Change buttons without the permission', async () => {
    await allow(['read', 'manage'])
    const w = await show(
      'move',
      move({
        From: '/lib/Claymore (2001) [alid-30583]',
        Dir: '/lib/Claymore (2001) [alid-30583]',
        Outcome: {
          dir: '/lib/Claymore (2001) [alid-30583]',
          title: 'Claymore',
          metadata: { raw: '30583', source: 1, code: 'al' },
          reasons: [
            { code: 'no_provider_dir', key: 'download.provider.create_dir' },
            { code: 'name_metadata', key: 'download.manga.name_template' }
          ]
        }
      })
    )
    expect(w.find('[data-test=reason-no_provider_dir]').text()).toContain(
      'Provider folders are off'
    )
    expect(w.text()).toContain('stays')
    expect(w.find('[data-test=outcome-change]').exists()).toBe(false)
  })

  it('add as another provider: nothing moves', async () => {
    const w = await show('add', {
      Title: 'Berserk',
      Path: '/lib/p/Berserk',
      Folder: 'p/Berserk',
      Bindings: null,
      Provider: 'q',
      SourceOf: { ID: 3, Title: 'Berserk', Provider: 'p', Folder: 'p/Berserk' },
      Watch: '',
      WatchID: 0,
      Processing: null,
      Download: '',
      Outcome: { dir: 'p/Berserk', title: 'Berserk', reasons: [{ code: 'extra_source' }] }
    })
    expect(w.find('[data-test=reason-extra_source]').text()).toContain('nothing moves')
  })
})
