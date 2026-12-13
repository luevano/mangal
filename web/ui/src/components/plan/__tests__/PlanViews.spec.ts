import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import PlanDialog from '@/components/PlanDialog.vue'
import { usePlan } from '@/stores/plan'
import type { ChangeResponse } from '@/api/schemas'

const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }, { path: '/library/:id', name: 'library-manga', component: { template: '<div/>' } }] })

const manga = (ID: number, Title: string) => ({ ID, Title, Parent: '/lib/mango-mangadex', Dir: Title, Chapters: 3, Sources: [{ Provider: 'mango-mangadex', MangaID: 'b', Title }] })
const version = (id: number, kind: string, extra = {}) => ({ id, download: '/lib/Berserk/1.cbz', kind, format: 'CBZ', size: 1, created: '2026-12-13T00:00:00Z', ...extra })
const fill = { provider: 'p', manga_id: 'b', manga_title: 'Berserk', folder: 'mango-mangadex/Berserk', from: 'mango-weebcentral', from_manga_title: 'Astro Baby',
  found: [{ number: 1, title: 'Couper', from_title: 'Chapter 1' }], not_found: [{ number: 2, title: '' }], downloaded: [], lines: ['get chapter 1'] }

async function show(kind: string, detail: unknown) {
  const p = usePlan()
  await p.open({ title: kind, verb: 'Go', run: async (): Promise<ChangeResponse> => ({ applied: false, plan: { kind, lines: ['plain text line'], hash: 'h', detail } }) })
  const w = mount(PlanDialog, { global: { plugins: [router] } })
  // the view, never the lines
  expect(w.find('[data-test=plan-lines]').exists()).toBe(false)
  expect(w.text()).not.toContain('plain text line')
  return w
}

describe('plan views', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('cover: both covers, where each file goes', async () => {
    const cv = { id: 2, source: 'al', file: 'al-abc.png', hash: 'h2', size: 1, added: '2026-12-13T00:00:00Z' }
    const w = await show('cover', { manga: 1, title: 'Berserk', cover: cv, file: 'cover.png', old: { ...cv, id: 1, source: 'file', file: 'file-def.jpg' }, old_file: 'cover.jpg' })
    expect(w.find('[data-test=cover-plan-old]').text()).toContain('.covers/file-def.jpg')
    expect(w.find('[data-test=cover-plan-new]').text()).toMatch(/\.covers\/al-abc\.png.*cover\.png/)
    expect(w.findAll('img').length).toBe(2)
  })

  it('repack: steps as badges, pages, active, the original', async () => {
    const w = await show('repack', { manga: 1, title: 'Berserk', split: true, webp: true, keep_original: true, chapters: [
      { chapter: 1, path: 'p/Berserk/1.cbz', target: 'p/Berserk/1.cbz', format: 'CBZ', to: 'CBZ', pages: 20, pages_after: 22, removed: [3], spreads: 3, right_to_left: true, webp: true },
      { chapter: 2, path: 'p/Berserk/2.cbz', format: 'CBZ', to: 'CBZ', pages: 10, pages_after: 10, nothing: true }
    ] })
    expect(w.find('[data-test=plan-counts]').text()).toContain('1 chapter repacked · 1 unchanged · originals kept in .versions/')
    expect(w.findAll('[data-test=repack-step]').map((b) => b.text())).toEqual(['removes page 3', 'splits 3 spreads right to left', 'WebP 90'])
    expect(w.find('[data-test=repack-row]').text()).toContain('20 → 22 pages')
    expect(w.find('[data-test=repack-row]').text()).toContain('active')
    expect(w.find('[data-test=repack-plan-disk]').exists()).toBe(true)
  })

  it('version: the version it gets, the one it has, the file', async () => {
    const w = await show('version', { manga: 1, title: 'Berserk', chapter: 1, path: 'p/Berserk/1.cbz', target: 'p/Berserk/1.cbz', version: version(2, 'repack', { steps: ['webp 90'] }), active: version(1, 'original') })
    expect(w.text()).toContain('Repack: webp 90')
    expect(w.text()).toContain('Original')
    expect(w.find('[data-test=file-chip]').text()).toBe('1.cbz')
  })

  it('add: folder, bindings, watch, processing', async () => {
    const w = await show('add', { Title: 'Berserk', Path: '/lib/p/Berserk', Folder: 'p/Berserk', Bindings: [{ source: 'al', id: '30002', default: true }], Provider: 'p', SourceOf: null, Watch: 'paused', WatchID: 0, Processing: { webp: true }, Download: 'all' })
    expect(w.find('[data-test=add-plan]').text()).toContain('p/Berserk')
    expect(w.text()).toContain('watch, paused')
    expect(w.text()).toContain('WebP 90')
    expect(w.text()).toContain('all')
  })

  it('move, delete, merge, forget: rows with the manga', async () => {
    let w = await show('move', { Manga: manga(1, 'Berserk'), Provider: { id: 'mango-weebcentral' }, To: { title: 'Berserk', id: 'x' }, HasSource: false, Full: true, Title: 'Berserk (2)',
      NameFromMetadata: false, From: '/lib/a/Berserk', Dir: '/lib/b/Berserk', Root: '/lib', ProviderDirName: '', Marker: null, Old: null, Watch: { id: 1, provider: 'p', title: 'B' }, Watched: null, Bindings: null })
    expect(w.text()).toContain('full move')
    expect(w.findAll('[data-test=file-chip]').map((c) => c.text())).toEqual(['a/Berserk', 'b/Berserk'])
    expect(w.text()).toContain('re-linked')
    w = await show('delete', { Manga: manga(1, 'Berserk'), Download: null, Missing: false, Chapters: 3 })
    expect(w.text()).toContain('3 chapters to the trash')
    w = await show('merge', { Keep: manga(1, 'Berserk'), Other: manga(2, 'Berserk (2)'), Moves: [{ From: '/x/2.cbz', To: '/y/2.cbz' }], Trashed: ['/x/1.cbz'] })
    expect(w.find('[data-test=plan-counts]').text()).toBe('1 chapter files moved in · 1 to the trash (it has them)')
    w = await show('forget', [manga(1, 'Berserk')])
    expect(w.text()).toContain('forgotten')
  })

  it('bind: old → new id, primary, marker', async () => {
    const w = await show('bind', { provider: 'p', manga_id: 'b', source: 'al', id: '2', previous: '1', title: 'Berserk', primary: true, was_primary: 'mu', marker: 'p/Berserk/.libmangal.json' })
    expect(w.find('[data-test=bind-plan]').text()).toContain('“Berserk”')
    expect(w.text()).toContain('p/Berserk/.libmangal.json')
  })

  it('fill and version fetch: chapter → the provider\'s, by name', async () => {
    const w = await show('version-fetch', fill)
    expect(w.find('[data-test=fetch-row]').text()).toContain('Chapter 1 “Couper”')
    expect(w.find('[data-test=fetch-row]').text()).toContain('“Chapter 1”')
    expect(w.find('[data-test=fetch-row]').text()).toContain('as a version')
    expect(w.find('[data-test=plan-counts]').text()).toBe('1 to get · 1 not there')
  })
})
