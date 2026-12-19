import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

async function setup(scopes: string[], answer: () => Response) {
  setActivePinia(createPinia())
  const calls: string[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    calls.push(`${input.method} ${input.url}`)
    return answer()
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
  const { useStatus } = await import('@/stores/status')
  useStatus().me = { name: 'ana', kind: 'user', scopes, admin: false, hide_unavailable: true }
  const { useToasts } = await import('@/stores/toasts')
  const { default: ZipButton } = await import('../ZipButton.vue')
  const w = mount(ZipButton, { props: { manga: 7 } })
  return { w, calls, toasts: useToasts() }
}

const busy = (code: string) => () =>
  Response.json({ error: 'busy', code }, { status: 429, headers: { 'Retry-After': '10' } })

describe('ZipButton', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
  })

  it('is hidden without zip', async () => {
    const { w } = await setup(['read', 'progress'], () => new Response(null, { status: 204 }))
    expect(w.find('[data-test=zip]').exists()).toBe(false)
  })

  it('checks, then downloads', async () => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const { w, calls, toasts } = await setup(
      ['read', 'progress', 'zip'],
      () => new Response(null, { status: 204 })
    )
    await w.find('[data-test=zip]').trigger('click')
    await flushPromises()
    expect(calls).toEqual(['GET http://localhost/api/v1/library/mangas/7/zip?check=true'])
    expect(click).toHaveBeenCalledOnce()
    expect(toasts.list).toHaveLength(0)
    expect(w.find('[data-test=zip]').classes()).toContain('disabled')
  })

  it.each([
    ['zip_busy_user', 'A zip of yours is already downloading'],
    ['zip_busy_server', 'The server is busy with other zips, try again in a moment']
  ])('tells %s and pauses', async (code, text) => {
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const { w, toasts } = await setup(['read', 'progress', 'zip'], busy(code))
    await w.find('[data-test=zip]').trigger('click')
    await flushPromises()
    expect(click).not.toHaveBeenCalled()
    expect(toasts.list.map((t) => t.text)).toEqual([text])
    expect(w.find('[data-test=zip]').classes()).toContain('disabled')
  })
})
