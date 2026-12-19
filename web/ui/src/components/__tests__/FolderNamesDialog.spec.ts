import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'

describe('FolderNamesDialog', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('checks the templates, previews the folders, inserts from the reference', async () => {
    vi.useFakeTimers()
    setActivePinia(createPinia())
    const previews: unknown[] = []
    const folders = [
      {
        from: 'Berserk',
        to: 'Berserk (1989) [alid-30002]',
        renamed: true,
        metadata_code: 'al',
        metadata_id: '30002',
        manga: 1,
        chapters: [{ from: '1.cbz', to: 'Chapter 1.cbz' }]
      },
      {
        from: 'Other',
        to: 'Other',
        fallback: true,
        gaps: [
          { kind: 'no_metadata', message: 'no metadata linked: the fallback template names it' }
        ]
      }
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.url.endsWith('/v1/config'))
        return Response.json([
          { key: 'download.manga.name_template', value: '{{ .Name | sanitize }}' },
          { key: 'download.manga.name_template_fallback', value: '{{ .Manga.Title | sanitize }}' }
        ])
      if (input.url.endsWith('/reference'))
        return Response.json([
          { expr: '.Manga.ID', description: "the provider's id", example: 'a1c7' }
        ])
      const body = (await input.json()) as { manga_template?: string }
      previews.push(body)
      if (body.manga_template?.includes('{{ .Name |'))
        return Response.json({ folders: [], manga_error: { message: 'unclosed action', line: 1 } })
      if (body.manga_template?.includes('Translators'))
        return Response.json({
          folders: [
            {
              from: 'Berserk',
              to: 'Berserk',
              manga: 1,
              gaps: [{ kind: 'template', message: 'index out of range: 0' }]
            }
          ]
        })
      return Response.json({ folders })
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
    const { default: FolderNamesDialog } = await import('../FolderNamesDialog.vue')
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { path: '/', component: { template: '<div />' } },
        { path: '/library/:id', name: 'library-manga', component: { template: '<div />' } }
      ]
    })
    const w = mount(FolderNamesDialog, { props: { open: false }, global: { plugins: [router] } })
    await w.setProps({ open: true })
    await flushPromises()
    // the saved templates: no template sent, the changes listed, summed up
    expect(previews[0]).toEqual({})
    expect(w.find('[data-test=folder-summary]').text()).toContain('1 renamed')
    expect(w.findAll('[data-test=folder-row]').map((r) => r.text())).toEqual([
      expect.stringContaining('Berserk → Berserk (1989) [alid-30002]')
    ])
    expect(w.find('[data-test=folder-apply]').text()).toBe('Rename')
    // a row opens: its paths, metadata, chapter files
    await w.find('[data-test=folder-row] button').trigger('click')
    expect(w.find('[data-test=folder-detail]').text()).toContain('Chapter 1.cbz')
    // the gaps filter
    await w.find('[data-test=folder-filter-gaps]').trigger('click')
    expect(w.find('[data-test=folder-renames]').text()).toContain('1 gap')
    await w.find('[data-test=folder-row] button').trigger('click')
    expect(w.find('[data-test=folder-renames]').text()).toContain('no metadata linked')

    // a broken template: its problem inline, no applying
    await w.find('[data-test=folder-template]').setValue('{{ .Name | sanitize')
    await vi.advanceTimersByTimeAsync(500)
    await flushPromises()
    expect(w.find('[data-test=template-error]').text()).toBe('line 1: unclosed action')
    expect(w.find('[data-test=folder-apply]').attributes('disabled')).toBeDefined()

    // the reference inserts at the caret
    const input = w.find('[data-test=folder-template]').element as HTMLInputElement
    await w.find('[data-test=folder-template]').setValue('x  y')
    input.setSelectionRange(2, 2)
    await w.find('[data-test=template-reference-toggle]').trigger('click')
    await w.find('[data-test=template-reference] button').trigger('click')
    expect(input.value).toBe('x {{ .Manga.ID }} y')
    await vi.advanceTimersByTimeAsync(500)
    await flushPromises()
    expect(previews[previews.length - 1]).toEqual({ manga_template: 'x {{ .Manga.ID }} y' })
    expect(w.find('[data-test=template-error]').exists()).toBe(false)
    expect(w.find('[data-test=folder-apply]').text()).toBe('Save and rename')

    // a template failing on a manga's data blocks it too, naming the manga
    await w.find('[data-test=folder-template]').setValue('{{ index .Metadata.Translators 0 }}')
    await vi.advanceTimersByTimeAsync(500)
    await flushPromises()
    expect(w.find('[data-test=template-fails]').text()).toBe(
      'It fails on 1 manga (Gaps lists them), e.g. Berserk: index out of range: 0'
    )
    expect(w.find('[data-test=folder-apply]').attributes('disabled')).toBeDefined()
  })
})
