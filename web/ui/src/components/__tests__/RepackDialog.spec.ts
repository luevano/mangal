import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

async function setup(pref: unknown) {
  setActivePinia(createPinia())
  const calls: { method: string; url: string; body?: unknown }[] = []
  vi.stubGlobal('fetch', async (input: Request | string, init?: RequestInit) => {
    const req = typeof input === 'string' ? new Request(`http://localhost${input}`, init) : input
    const url = new URL(req.url)
    const body = req.method === 'GET' ? undefined : await req.json()
    calls.push({ method: req.method, url: url.pathname, body })
    if (url.pathname.endsWith('/me/ui/repack.active')) return Response.json({ value: pref })
    if (url.pathname.endsWith('/processing/profiles')) return Response.json([])
    if (url.pathname.endsWith('/library/processing'))
      return Response.json({
        default: {},
        upscalers: [
          { tool: 'waifu2x', key: 'tools.waifu2x.path', ready: true },
          { tool: 'realesrgan', key: 'tools.realesrgan.path', ready: false }
        ]
      })
    if (url.pathname.endsWith('/chapter-info')) return Response.json({ download: {}, info: { pages: 20, width: 1000, height: 1500 } })
    if (url.pathname.endsWith('/pages')) return Response.json({ format: 'CBZ', pages: [0, 1, 2].map((index) => ({ index, name: `${index}.png`, size: 1, type: 'image/png' })) })
    if (url.pathname.endsWith('/keep-original')) return Response.json({ manga: 7, versions: [], keep_original: body.keep, keep_original_default: false })
    if (url.pathname.endsWith('/versions'))
      return Response.json({
        manga: 7,
        versions: [],
        keep_original: '',
        keep_original_default: false,
        upscalers: [
          { tool: 'waifu2x', key: 'tools.waifu2x.path', ready: true },
          { tool: 'realesrgan', key: 'tools.realesrgan.path', ready: false }
        ]
      })
    return Response.json({ applied: false, plan: { kind: 'repack', hash: 'h', summary: 's', lines: [] } })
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
  const { useStatus } = await import('@/stores/status')
  useStatus().me = { name: 'ana', kind: 'user', scopes: ['read', 'manage'], admin: false, hide_unavailable: true }
  const { usePlan } = await import('@/stores/plan')
  const { default: RepackDialog } = await import('../RepackDialog.vue')
  const w = mount(RepackDialog, { props: { open: true, manga: 7, title: 'Berserk', paths: ['/lib/B/1.cbz'], label: 'chapter 1' } })
  await flushPromises()
  return { w, calls, plan: usePlan() }
}

describe('RepackDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('picks pages to remove and plans the repack, made active by default, saying the original goes to the trash', async () => {
    const { w, calls, plan } = await setup(null)
    const open = vi.spyOn(plan, 'open').mockResolvedValue()
    expect((w.find('[data-test=repack-active]').element as HTMLInputElement).checked).toBe(true)
    expect(w.find('[data-test=repack-outcome]').text()).toContain('go to the trash')
    expect(w.find('[data-test=repack-disk-warning]').exists()).toBe(false)
    const pages = w.findAll('[data-test=repack-page]')
    expect(pages).toHaveLength(3)
    await pages[2]!.trigger('click')
    await pages[0]!.trigger('click')
    await w.find('[data-test=processing-split]').setValue(true)
    await w.find('form').trigger('submit')
    expect(open).toHaveBeenCalledWith(expect.objectContaining({ title: 'Repack chapter 1 of Berserk', verb: 'Repack' }))
    await open.mock.calls[0]![0].run(false, {})
    const post = calls.find((c) => c.method === 'POST')!
    expect(post.url).toBe('/api/v1/library/mangas/7/repack')
    expect(post.body).toEqual({ chapters: [{ path: '/lib/B/1.cbz', remove: [1, 3] }], split: true })
  })

  it('says a PDF can only be read', async () => {
    const { w } = await setup(null)
    expect(w.find('[data-test=processing-pdf-help]').exists()).toBe(false)
    await w.find('[data-test=processing-format]').setValue('PDF')
    expect(w.find('[data-test=processing-pdf-help]').text()).toContain("can't be repacked again or compared")
  })

  it('remembers "make it active" off, keeping originals warns about disk space', async () => {
    const { w, calls } = await setup(false)
    expect((w.find('[data-test=repack-active]').element as HTMLInputElement).checked).toBe(false)
    expect(w.find('[data-test=repack-outcome]').text()).toContain('stay as they are')
    await w.find('[data-test=repack-active]').setValue(true)
    expect(calls.find((c) => c.method === 'PUT' && c.url.endsWith('repack.active'))!.body).toEqual({ value: null })
    await w.find('[data-test=repack-keep]').setValue('on')
    await flushPromises()
    expect(w.find('[data-test=repack-disk-warning]').exists()).toBe(true)
    expect(w.find('[data-test=repack-outcome]').text()).toContain('kept next to them')
  })

  it('offers the upscalers set up, the others disabled naming their setting, and sends the upscale with the job queued', async () => {
    const { w, calls, plan } = await setup(null)
    const open = vi.spyOn(plan, 'open').mockResolvedValue()
    const options = w.findAll('[data-test=processing-upscale] option')
    expect(options.map((o) => o.attributes('disabled') !== undefined)).toEqual([false, false, true])
    expect(options[2]!.text()).toContain('(not set up)')
    // its setting: a link for who may set it, else who to ask
    expect(w.find('[data-test=upscaler-setup]').text()).toContain('tools.realesrgan.path')
    await w.find('[data-test=processing-upscale]').setValue('waifu2x')
    await w.find('[data-test=processing-noise]').setValue(1)
    await w.find('[data-test=processing-scale]').setValue(4)
    await w.find('form').trigger('submit')
    const spec = open.mock.calls[0]![0]
    await spec.run(false, {})
    expect(calls.find((c) => c.method === 'POST')!.body).toEqual({ chapters: [{ path: '/lib/B/1.cbz' }], upscale: { tool: 'waifu2x', scale: 4, noise: 1 } })
    spec.onApplied!({ applied: true, job: { id: 9 } } as never)
    expect(w.emitted('queued')).toEqual([[9, ['/lib/B/1.cbz']]])
  })

  it('sends the split at the fold and another format, a format alone being a repack', async () => {
    const { w, calls, plan } = await setup(null)
    const open = vi.spyOn(plan, 'open').mockResolvedValue()
    expect(w.find('[data-test=processing-split-mode]').exists()).toBe(false)
    await w.find('[data-test=processing-format]').setValue('ZIP')
    expect((w.find('[type=submit]').element as HTMLButtonElement).disabled).toBe(false)
    await w.find('[data-test=processing-split]').setValue(true)
    await w.find('[data-test=processing-split-mode]').setValue('fold')
    await w.find('form').trigger('submit')
    await open.mock.calls[0]![0].run(false, {})
    expect(calls.find((c) => c.method === 'POST')!.body).toEqual({ chapters: [{ path: '/lib/B/1.cbz' }], split: true, split_mode: 'fold', format: 'ZIP' })
  })
})
