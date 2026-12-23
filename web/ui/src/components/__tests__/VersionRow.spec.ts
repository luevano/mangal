import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { ChapterVersion, LibraryChapter } from '@/api/schemas'
import { libraryChapterColumns } from '@/composables/chapterColumns'

const chapter = {
  download: {
    path: '/lib/C/1.cbz',
    provider: 'mango-mangaplus',
    manga_id: 'm',
    manga_title: 'Chainsaw Man',
    volume: 0,
    chapter: 1,
    chapter_title: 'Dog & Chainsaw',
    format: 'CBZ',
    pages: 55,
    downloaded: '2026-12-01T10:00:00Z'
  },
  reads: 0
} as unknown as LibraryChapter
const original: ChapterVersion = {
  id: 1,
  download: '/lib/C/1.cbz',
  kind: 'original',
  provider: 'mango-mangaplus',
  manga_title: 'Chainsaw Man',
  chapter_title: 'Dog & Chainsaw',
  format: 'CBZ',
  size: 14000000,
  pages: 55,
  created: '2026-12-01T10:00:00Z',
  active: true
}
const colored: ChapterVersion = {
  id: 2,
  download: '/lib/C/1.cbz',
  file: '1-fd79b1a2.cbz',
  kind: 'provider',
  provider: 'mango-mangadex',
  manga_title: 'Chainsaw Man (Official Colored)',
  chapter_title: 'Dog & Chainsaw',
  format: 'CBZ',
  page_format: 'webp',
  size: 172000000,
  pages: 57,
  created: '2026-12-18T10:00:00Z'
}
const repack: ChapterVersion = {
  id: 3,
  download: '/lib/C/1.cbz',
  file: '1-aa.cbz',
  kind: 'repack',
  steps: ['split spreads'],
  source: 2,
  format: 'PDF',
  size: 1000,
  created: '2026-12-18T11:00:00Z'
}
const versions = [original, colored, repack]

async function setup(scopes: string[], version: ChapterVersion, last = false) {
  setActivePinia(createPinia())
  vi.stubGlobal('fetch', async () => Response.json([]))
  vi.resetModules()
  const { useStatus } = await import('@/stores/status')
  useStatus().me = { name: 'ana', kind: 'user', scopes, admin: false, hide_unavailable: true }
  const { usePlan } = await import('@/stores/plan')
  const { default: VersionRow } = await import('../VersionRow.vue')
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div/>' } },
      { path: '/read/library/:id', name: 'read-library', component: { template: '<div/>' } }
    ]
  })
  const w = mount(
    {
      components: { VersionRow },
      props: ['version', 'last'],
      template: `<table><tbody><VersionRow :version="version" :versions="versions" :chapter="chapter" :manga="11" manga-title="Chainsaw Man" :last="last" :cols="cols" /></tbody></table>`,
      data: () => ({ versions, chapter, cols: libraryChapterColumns(() => false) })
    },
    { props: { version, last }, global: { plugins: [router] } }
  )
  await flushPromises()
  return { w, router, plan: usePlan() }
}

describe('VersionRow', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('says where the version came from: the full origin title, the extra in bold, its provider', async () => {
    const { w } = await setup(['read'], colored)
    expect(w.find('[data-test=version-title]').text()).toBe('Chainsaw Man (Official Colored)')
    expect(w.find('[data-test=version-title] strong').text()).toBe('(Official Colored)')
    expect(w.find('[data-test=version-provider]').text()).toContain('mango-mangadex')
    // no kind badge: the Provider column names it
    expect(w.find('[data-test=version-kind]').exists()).toBe(false)
    expect(w.find('[data-test=version-in-use]').exists()).toBe(false)
    // badges never act: nothing clickable in them
    expect(w.find('[data-test=version-badges] button').exists()).toBe(false)
    // read only: info and read, nothing that changes it
    expect(w.find('[data-test=version-info]').exists()).toBe(true)
    expect(w.find('[data-test=read-version]').exists()).toBe(true)
    for (const t of ['use-version', 'repack-version', 'delete-version'])
      expect(w.find(`[data-test=${t}]`).exists()).toBe(false)
  })

  it('a repack: the title of its source, its steps after it, its source provider, no compare or repack of a PDF', async () => {
    const { w } = await setup(['read', 'manage'], repack)
    expect(w.find('[data-test=version-title]').text()).toBe(
      'Chainsaw Man (Official Colored) · split spreads'
    )
    expect(w.find('[data-test=version-title] strong').text()).toBe('(Official Colored)')
    expect(w.find('[data-test=version-steps]').classes()).toContain('text-secondary')
    expect(w.find('[data-test=version-provider]').text()).toContain('mango-mangadex')
    expect(w.find('[data-test=version-kind]').text()).toBe('processed')
    expect(w.find('[data-test=compare-version]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test=repack-version]').attributes('disabled')).toBeDefined()
  })

  it('its actions: read without switching, use and delete through the plan, info, repack, compare', async () => {
    const { w, router, plan } = await setup(['read', 'manage'], colored)
    const open = vi.spyOn(plan, 'open').mockResolvedValue()
    await w.find('[data-test=use-version]').trigger('click')
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Use another version of chapter 1', verb: 'Use' })
    )
    await w.find('[data-test=delete-version]').trigger('click')
    expect(open).toHaveBeenLastCalledWith(
      expect.objectContaining({ title: 'Delete a version of chapter 1', verb: 'Delete' })
    )
    await w.find('[data-test=read-version]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/read/library/11?path=/lib/C/1.cbz&version=2')
    const row = w.findComponent({ name: 'VersionRow' })
    await w.find('[data-test=version-info]').trigger('click')
    await w.find('[data-test=repack-version]').trigger('click')
    await w.find('[data-test=compare-version]').trigger('click')
    expect(row.emitted('info')).toHaveLength(1)
    expect(row.emitted('repack')).toHaveLength(1)
    expect((row.emitted('compare')?.[0]?.[0] as ChapterVersion).id).toBe(1)
    // the chapter row's four group cells, the same slots: info | read, use | repack, save, compare | delete
    expect(w.findAll('td.row-tools').map((td) => td.findAll('.btn').length)).toEqual([1, 2, 3, 1])
    // delete has no ▸, as the chapter row's delete
    expect(w.find('[data-test=delete-version]').classes()).not.toContain('opens')
  })

  it("saves the file of this version, in the slot of the chapter row's save", async () => {
    const { w } = await setup(['read'], colored)
    const save = w.find('[data-test=save-version]')
    expect(save.attributes('href')).toBe(
      '/api/v1/library/mangas/11/file?path=%2Flib%2FC%2F1.cbz&version=2'
    )
    expect(w.find('[data-test=tools-file]').find('[data-test=save-version]').exists()).toBe(true)
  })

  it("its format with what its pages are, as the chapter row's", async () => {
    const { w } = await setup(['read'], colored)
    expect(w.text()).toContain('CBZ (webp)')
    expect(w.find('[data-test=page-format]').text()).toBe('(webp)')
  })

  it('a branch of the tree: ├ in the middle, └ the last', async () => {
    let { w } = await setup(['read'], colored)
    // in the # column, whatever its place
    expect(w.find('td[data-col=number]').classes()).toContain('tree-branch')
    expect(w.find('td.tree-branch').classes()).not.toContain('tree-last')
    ;({ w } = await setup(['read'], colored, true))
    expect(w.find('td.tree-branch').classes()).toContain('tree-last')
  })
})
