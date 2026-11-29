import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('TrackingPanel', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('turns a tracker on with only what changed, and off', async () => {
    setActivePinia(createPinia())
    const sent: { method: string; url: string; body?: unknown }[] = []
    let tracking = [
      { tracker: 'anilist', name: 'AniList', enabled: true, account: 'david', id: '30002', tracked: true, started: '2026-01-02', progress: 10, suggestion: 12 },
      { tracker: 'kitsu', name: 'Kitsu', enabled: true, id: '7', tracked: false, progress: 0, suggestion: 12 },
      { tracker: 'myanimelist', name: 'MyAnimeList', enabled: true, tracked: false, progress: 0, suggestion: 12 }
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'GET') return Response.json(tracking)
      if (input.method === 'DELETE') {
        sent.push({ method: 'DELETE', url: input.url })
        return new Response(null, { status: 204 })
      }
      sent.push({ method: input.method, url: input.url, body: await input.json() })
      return Response.json({ ...tracking[1], tracked: true, progress: 12, synced: true })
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
    const { default: TrackingPanel } = await import('../TrackingPanel.vue')
    const w = mount(TrackingPanel, { props: { manga: 4 } })
    await flushPromises()
    // no id: it can't be turned on
    expect((w.find('#track-myanimelist').element as HTMLInputElement).disabled).toBe(true)
    expect(w.find('[data-test=tracking-myanimelist]').text()).toContain('No id')
    // Kitsu on as shown (the suggestion): nothing set exactly
    await w.find('#track-kitsu').setValue(true)
    expect((w.find('#read-kitsu').element as HTMLInputElement).value).toBe('12')
    await w.find('[data-test=tracking-kitsu] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[0]).toEqual({ method: 'PUT', url: expect.stringContaining('/v1/library/mangas/4/tracking/kitsu'), body: {} })
    // AniList's chapters read changed: set exactly
    await w.find('#read-anilist').setValue(4)
    await w.find('[data-test=tracking-anilist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[1]!.body).toEqual({ progress: 4 })
    // off
    tracking = tracking.map((t) => ({ ...t }))
    await w.find('#track-anilist').setValue(false)
    await w.find('[data-test=tracking-anilist] [data-test=tracking-save]').trigger('click')
    await flushPromises()
    expect(sent[2]).toEqual({ method: 'DELETE', url: expect.stringContaining('/v1/library/mangas/4/tracking/anilist') })
  })
})
