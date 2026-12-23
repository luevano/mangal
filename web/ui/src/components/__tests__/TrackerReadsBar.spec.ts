import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

afterEach(() => vi.unstubAllGlobals())

describe('TrackerReadsBar', () => {
  it("asks before turning on the account's sync, then switches this manga alone", async () => {
    setActivePinia(createPinia())
    const state = { auto: false, off: false }
    const puts: [string, unknown][] = []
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
    vi.stubGlobal('fetch', async (r: Request) => {
      if (r.method === 'PUT') {
        const body = await r.json()
        puts.push([new URL(r.url).pathname, body])
        if ('value' in body) state.auto = body.value
        else state.off = body.off
      }
      return Response.json({ ...state })
    })
    vi.resetModules()
    const { useStatus } = await import('@/stores/status')
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'write', 'progress'],
      admin: false,
      hide_unavailable: true
    }
    const { useConfirm } = await import('@/stores/confirm')
    const { default: Bar } = await import('../TrackerReadsBar.vue')
    const w = mount(Bar, { props: { manga: 7 } })
    await flushPromises()
    const box = w.get<HTMLInputElement>('[data-test=reads-manga]')
    const flip = async (on: boolean) => {
      box.element.checked = on
      await box.trigger('change')
      await flushPromises()
    }
    await flip(true)
    expect(useConfirm().spec?.body).toContain('whole account')
    useConfirm().done(false)
    await flushPromises()
    expect(puts).toEqual([])
    expect(box.element.checked).toBe(false)
    await flip(true)
    useConfirm().done(true)
    await flushPromises()
    expect(box.element.checked).toBe(true)
    await flip(false)
    expect(puts).toEqual([
      ['/api/v1/me/settings/read.from_trackers', { value: true }],
      ['/api/v1/me/tracking/reads/7', { off: true }]
    ])
  })
})
