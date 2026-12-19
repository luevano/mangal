import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('ProcessingDialog', () => {
  afterEach(() => vi.unstubAllGlobals())

  it("saves a manga's own steps, then offers to repack the chapters already there", async () => {
    setActivePinia(createPinia())
    const calls: { method: string; url: string; body?: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(`http://localhost${input}`, init) : input
      const url = new URL(req.url)
      const body = req.method === 'GET' ? undefined : await req.json()
      calls.push({ method: req.method, url: url.pathname, body })
      if (url.pathname.endsWith('/processing/profiles')) return Response.json([])
      if (url.pathname.endsWith('/library/processing'))
        return Response.json({
          default: {},
          upscalers: [
            { tool: 'waifu2x', key: 'tools.waifu2x.path', ready: true },
            { tool: 'realesrgan', key: 'tools.realesrgan.path', ready: false }
          ]
        })
      if (url.pathname.endsWith('/versions'))
        return Response.json({ manga: 7, versions: [], keep_original_default: false })
      if (url.pathname.endsWith('/versions/processing'))
        return Response.json({
          manga: 7,
          versions: [],
          keep_original_default: false,
          processing: body.processing
        })
      return Response.json({
        applied: false,
        plan: { kind: 'repack', hash: 'h', summary: 's', lines: [] }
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
    const { usePlan } = await import('@/stores/plan')
    const { default: ProcessingDialog } = await import('../ProcessingDialog.vue')
    const w = mount(ProcessingDialog, {
      props: { open: false, manga: 7, title: 'Berserk', paths: ['/lib/B/1.cbz', '/lib/B/2.cbz'] }
    })
    await w.setProps({ open: true })
    await flushPromises()
    expect(w.find('[data-test=processing-pick]').text()).toContain('Server default (nothing)')
    await w.find('[data-test=processing-pick]').setValue('custom')
    const tools = w.findAll('[data-test=processing-upscale] option')
    expect(tools[2]!.attributes('disabled')).toBeDefined()
    await w.find('[data-test=processing-upscale]').setValue('waifu2x')
    await w.find('[data-test=processing-webp]').setValue(true)
    await w.find('[data-test=processing-split]').setValue(true)
    await w.find('[data-test=processing-split-mode]').setValue('fold')
    await w.find('[data-test=processing-format]').setValue('TARGZ')
    expect(w.find('[data-test=processing-disk-warning]').exists()).toBe(false)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(calls.find((c) => c.method === 'PUT')!.body).toEqual({
      processing: {
        upscale: { tool: 'waifu2x', scale: 2 },
        webp: true,
        split: true,
        split_mode: 'fold',
        format: 'TARGZ'
      }
    })
    expect(w.find('[data-test=processing-offer]').text()).toContain(
      'Repack the 2 chapters already here too?'
    )
    const open = vi.spyOn(usePlan(), 'open').mockResolvedValue()
    await w.find('[data-test=processing-repack]').trigger('click')
    await open.mock.calls[0]![0].run(false, {})
    expect(calls[calls.length - 1]!.body).toEqual({
      chapters: [{ path: '/lib/B/1.cbz' }, { path: '/lib/B/2.cbz' }],
      split: true,
      split_mode: 'fold',
      format: 'TARGZ',
      upscale: { tool: 'waifu2x', scale: 2 },
      webp: true
    })
  })
})
