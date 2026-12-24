import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const list = {
  manga: 7,
  default: { kind: 'none', cover_file: true, auto: true },
  volumes: [
    {
      number: 1,
      title: 'The Start',
      cover: 4,
      covers: [4],
      complete: true,
      size: 2048,
      chapters: [
        { number: 1, path: 'M/1.cbz', source: 'manual', size: 1024 },
        { number: 2, path: 'M/2.cbz', size: 1024 }
      ]
    },
    {
      number: 2,
      complete: false,
      size: 1024,
      chapters: [{ number: 3, path: 'M/3.cbz', size: 1024 }],
      missing: [{ number: 4 }, { number: 5 }]
    }
  ],
  loose: [{ number: 6, path: 'M/6.cbz', size: 1 }]
}

async function setup(own?: object) {
  setActivePinia(createPinia())
  const calls: { url: string; body?: unknown }[] = []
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
  vi.stubGlobal('fetch', async (raw: Request | string, init?: RequestInit) => {
    const input = typeof raw === 'string' ? new Request(raw, init) : raw
    const url = new URL(input.url)
    calls.push({
      url: `${input.method} ${url.pathname}${url.search}`,
      body: input.method === 'GET' ? undefined : await input.json()
    })
    if (url.pathname.endsWith('/library/layout'))
      return Response.json({
        plan: { kind: 'layout', hash: 'h', summary: 's', lines: [], nothing: true }
      })
    if (url.pathname.endsWith('/volumes/languages'))
      return Response.json([{ number: 7.5, languages: ['es-la', 'fr'] }])
    if (url.pathname.endsWith('/covers')) return Response.json({ manga: 7, covers: [] })
    if (url.pathname.includes('/library/mangas/7/')) return Response.json({ ...list, ...own })
    return Response.json([])
  })
  vi.resetModules()
  const { useStatus } = await import('@/stores/status')
  useStatus().me = {
    name: 'ana',
    kind: 'user',
    scopes: ['read', 'browse', 'write', 'manage'],
    admin: false,
    hide_unavailable: true
  }
  const { default: VolumesPanel } = await import('../VolumesPanel.vue')
  const w = mount(VolumesPanel, { props: { manga: 7, title: 'M' }, attachTo: document.body })
  await flushPromises()
  return { w, calls }
}

afterEach(() => vi.unstubAllGlobals())

describe('VolumesPanel', () => {
  it('lists the volumes with what is missing, and the chapters in none', async () => {
    const { w } = await setup()
    const rows = w.findAll('[data-test=volume]')
    expect(rows.map((r) => r.text())).toEqual([
      expect.stringMatching(/Vol\. 1: The Start.*ch\. 1-2.*complete.*by hand/),
      expect.stringMatching(/Vol\. 2.*ch\. 3.*missing 4-5/)
    ])
    expect(w.get('[data-test=volume-loose]').text()).toContain('6')
    // as downloaded: nothing to apply
    expect(w.find('[data-test=apply-layout]').exists()).toBe(false)
  })

  it('says which languages the extras are in, and offers another provider', async () => {
    const { w, calls } = await setup({
      site: 'mango-mangadex',
      language: 'en',
      checked: '2026-12-23T10:00:00Z',
      volumes: [
        {
          number: 1,
          complete: true,
          size: 1,
          chapters: [{ number: 1, path: 'M/.chapters/1.cbz', size: 1, in_file: true }],
          extras: [{ number: 7.5 }]
        }
      ]
    })
    await w.setProps({ download: vi.fn(), canOther: true })
    const row = w.get('[data-test=volume]')
    expect(row.text()).toMatch(/complete.*7\.5 only in other languages/)
    expect(row.find('[data-test=get-missing]').exists()).toBe(false)
    await row.get('[data-test=volume-head]').trigger('click')
    const extra = row.findAll('[data-test=volume-chapter]')[1]
    expect(extra!.text()).toContain('only in other languages')
    await extra!.get('[data-test=choose-source]').trigger('click')
    await extra!.get('[data-test=get-from-other]').trigger('click')
    expect(w.emitted('other')).toEqual([[[{ number: 7.5 }]]])
    expect(w.get('[data-test=volumes-language]').text()).toContain('English')
    // asked once, when opened
    const asked = () => calls.filter((c) => c.url.includes('/volumes/languages'))
    expect(asked()).toHaveLength(0)
    await row.get('[data-test=volume-extras]').trigger('click')
    await flushPromises()
    expect(asked()).toHaveLength(1)
    expect(row.get('[data-test=extra-languages]').text()).toBe('7.5Latin American Spanish, French')
  })

  it('opens a volume to its chapters, and gets the missing in place', async () => {
    const { w } = await setup()
    const download = vi.fn(async () => {
      throw new Error('off')
    })
    await w.setProps({ download })
    const row = w.findAll('[data-test=volume]')[1]!
    await row.get('[data-test=open-volume]').trigger('click')
    expect(row.findAll('[data-test=volume-chapter]')).toHaveLength(3)
    await row.get('[data-test=get-chapter]').trigger('click')
    await flushPromises()
    expect(download).toHaveBeenLastCalledWith([{ number: 4 }])
    await row.get('[data-test=get-missing]').trigger('click')
    await flushPromises()
    expect(download).toHaveBeenLastCalledWith([{ number: 4 }, { number: 5 }])
    expect(row.get('[data-test=volume-failed]').text()).toBe('off')
    await row.get('[data-test=set-volume-of]').trigger('click')
    expect(w.emitted('set')).toEqual([[[{ number: 3 }], 2]])
  })

  it('says how each volume is on disk, and how many the setting is ahead of', async () => {
    const { w } = await setup({
      layout: { kind: 'files', cover_file: true, auto: true },
      volumes: [
        { ...list.volumes[0], on_disk: 'file', file: { file: 'M Vol. 1.cbz' } },
        { ...list.volumes[0], number: 2, on_disk: 'ready' }
      ]
    })
    expect(w.findAll('[data-test=volume-on-disk]').map((b) => b.text())).toEqual([
      'one file',
      'separate files, ready to update'
    ])
    expect(w.get('[data-test=apply-layout]').text()).toBe('Update files (1)')
  })

  it("saves the manga's own layout, or plans and saves it", async () => {
    const { w: panel, calls } = await setup()
    await panel.get('[data-test=open-layout]').trigger('click')
    expect(panel.emitted('layout')).toHaveLength(1)
    const { default: LayoutDialog } = await import('../LayoutDialog.vue')
    const w = mount(LayoutDialog, {
      props: { open: true, mangas: [7], title: 'M', list: list as never },
      attachTo: document.body
    })
    await flushPromises()
    await w.get('[data-test=layout-kind-files]').trigger('click')
    await w.get('[data-test=layout-format]').setValue('EPUB')
    // taken out of an EPUB they couldn't be
    expect(w.get<HTMLInputElement>('[data-test=layout-pack-true]').element.disabled).toBe(true)
    await w.get('[data-test=layout-format]').setValue('CBZ')
    await w.get('[data-test=layout-pack-true]').trigger('click')
    await w.get('[data-test=layout-dialog] form').trigger('submit')
    await flushPromises()
    expect(calls.find((c) => c.url.startsWith('POST /api/v1/library/layout'))).toMatchObject({
      body: { mangas: [7], save: true, layout: { kind: 'files', format: 'CBZ', pack: true } }
    })
    await w.get('[data-test=layout-save]').trigger('click')
    await flushPromises()
    expect(calls.find((c) => c.url === 'PUT /api/v1/library/mangas/7/layout')?.body).toMatchObject({
      layout: { kind: 'files' }
    })
  })

  it('updates the files of one volume, complete or not', async () => {
    const { w, calls } = await setup({ layout: { kind: 'folders' } })
    await w.findAll('[data-test=apply-volume]')[1]!.trigger('click')
    await flushPromises()
    expect(calls.find((c) => c.url.startsWith('POST /api/v1/library/layout'))?.body).toMatchObject({
      mangas: [7],
      volumes: [2],
      incomplete: true
    })
  })

  it('makes a volume file by hand: covers, pages left out, then the plan', async () => {
    const chapters = list.volumes[0]!.chapters
    const { w, calls } = await setup({
      volumes: [{ ...list.volumes[0], book: { covers: [4], chapters } }],
      pages: [0, 1, 2, 3].map((index) => ({ index }))
    })
    await w.find('[data-test=file-volume]').trigger('click')
    await flushPromises()
    const all = (s: string) => [...document.querySelectorAll<HTMLElement>(s)]
    expect(all('[data-test=builder-chapter]')).toHaveLength(2)
    const first = all('[data-test=builder-chapter]')[0]!
    const page = (n: number) => first.querySelectorAll<HTMLElement>('[data-test=repack-page]')[n]!
    page(0).click()
    await flushPromises()
    page(2).dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true }))
    all('[data-test=builder-cover]')[0]!.click()
    await flushPromises()
    expect(first.querySelector('[data-test=builder-pages]')!.textContent).toContain('1 of 4')
    document
      .querySelector('[data-test=volume-builder] form, form[data-test=volume-builder]')!
      .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
    await flushPromises()
    expect(calls.find((c) => c.url.startsWith('POST /api/v1/library/layout'))?.body).toMatchObject({
      mangas: [7],
      volumes: [1],
      make: { covers: [], chapters: [{ path: 'M/1.cbz', remove: [1, 2, 3] }] }
    })
  })
})
