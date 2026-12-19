import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createRouter, createMemoryHistory } from 'vue-router'
import PlanDialog from '../PlanDialog.vue'
import { usePlan } from '@/stores/plan'
import type { ChangeResponse } from '@/api/schemas'
import type { MetadataRewrite } from '@/composables/rewriteMetadata'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: { template: '<div/>' } },
    { path: '/library/:id', name: 'library-manga', component: { template: '<div/>' } }
  ]
})

const empty = {
  Fields: null,
  Chapters: null,
  Unchanged: 0,
  Kept: null,
  Skipped: null,
  SeriesJSON: false,
  Cover: false,
  Marker: false,
  Warnings: null,
  Binding: null,
  Title: '',
  Note: ''
}
function berserk(kept: string[]): MetadataRewrite {
  return {
    ...empty,
    Manga: { ID: 1, Title: 'Berserk' },
    ID: { raw: '30002', code: 'al' },
    Title: 'Berserk',
    Binding: { origin: 'automatic', score: 0.91 },
    Fields: [
      { Name: 'Series', Old: ['Dark Gathering'], New: 'Berserk', Files: 1 },
      ...(kept.length ? [] : [{ Name: 'Publisher', Old: ['Shueisha'], New: '', Files: 1 }])
    ],
    Kept: kept.length ? kept : null,
    Chapters: [{ Path: '/lib/Berserk/[0001.0] Chapter 1.cbz', Format: 'CBZ' }],
    Skipped: [{ Download: { Path: '/lib/Berserk/3.pdf', Format: 'PDF' }, Why: 'no ComicInfo.xml' }],
    SeriesJSON: true
  }
}
const rewrites = (kept: string[]): MetadataRewrite[] => [
  berserk(kept),
  { ...empty, Manga: { ID: 2, Title: 'Done' }, ID: { raw: '1', code: 'al' }, Unchanged: 3 },
  {
    ...empty,
    Manga: { ID: 3, Title: 'Unlinked' },
    ID: { raw: '', code: '' },
    Note: 'no metadata link'
  }
]

describe('RewritePlan', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('rows per manga, fields old → new, a removed one kept plans again', async () => {
    const p = usePlan()
    const sent: string[][] = []
    const kept: string[] = []
    await p.open({
      title: 'Rewrite',
      verb: 'Rewrite',
      keep: { label: '', options: () => [], kept },
      run: async (): Promise<ChangeResponse> => {
        sent.push([...kept])
        return {
          applied: false,
          plan: {
            kind: 'rewrite-metadata',
            lines: ['text'],
            hash: String(kept.length),
            detail: { Rewrites: rewrites(kept), Removable: ['Publisher'] }
          }
        }
      }
    })
    const w = mount(PlanDialog, { global: { plugins: [router] } })
    expect(w.find('[data-test=plan-lines]').exists()).toBe(false)
    expect(w.find('[data-test=rewrite-summary]').text()).toMatch(
      /3 mangas · 2 files changed · 3 unchanged · 1 skipped · 1 without metadata/
    )
    // the changes only, then all
    expect(w.findAll('[data-test=rewrite-row]').map((r) => r.text())).toEqual([
      expect.stringContaining('Berserk')
    ])
    expect(w.find('[data-test=rewrite-row]').text()).toContain('1 chapter files')
    expect(w.find('[data-test=rewrite-row]').text()).toContain('1 skipped (PDF)')
    expect(w.find('[data-test=rewrite-row]').text()).toContain('series.json')
    await w.find('[data-test=rewrite-filter-all]').trigger('click')
    expect(w.findAll('[data-test=rewrite-row]').map((r) => r.text())).toEqual([
      expect.stringContaining('Berserk'),
      expect.stringContaining('unchanged'),
      expect.stringContaining('no metadata link')
    ])
    // opened: the metadata used, the fields, the files
    await w.find('[data-test=rewrite-row] button').trigger('click')
    const d = w.find('[data-test=rewrite-detail]')
    expect(d.find('[data-test=rewrite-origin] [data-test=match-pill]').exists()).toBe(true)
    expect(d.find('[data-test=rewrite-origin]').text()).toContain('91%')
    expect(d.find('[data-test=rewrite-fields]').text()).toContain('Dark Gathering')
    expect(d.find('mark').text()).toBe('Berserk')
    expect(d.text()).toContain('[0001.0] Chapter 1.cbz')
    expect(d.find('[data-test=rewrite-skipped]').text()).toContain('3.pdf (PDF): no ComicInfo.xml')
    // removed unless kept: unticked, a tick plans again with it kept
    const box = d.find('[data-test=rewrite-fields] input')
    expect((box.element as HTMLInputElement).checked).toBe(false)
    await box.setValue(true)
    await new Promise((r) => setTimeout(r, 0))
    expect(sent).toEqual([[], ['Publisher']])
    const fields = w.find('[data-test=rewrite-fields]')
    expect(fields.text()).toContain('kept')
    expect((fields.find('input').element as HTMLInputElement).checked).toBe(true)
  })
})
