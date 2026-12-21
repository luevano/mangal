import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useChanges } from '@/stores/changes'
import { useEvents } from '@/stores/events'
import { useStatus } from '@/stores/status'

async function render(answer: unknown, props: Record<string, unknown>) {
  const asked: string[] = []
  vi.stubGlobal('fetch', async (req: Request) => {
    asked.push(new URL(req.url, 'http://localhost').search)
    return new Response(JSON.stringify(answer), { headers: { 'Content-Type': 'application/json' } })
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
  const { default: DownloadProcessingBadge } = await import('../DownloadProcessingBadge.vue')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = {
    name: 'r',
    kind: 'user',
    scopes: ['read', 'manage', 'admin'],
    admin: true,
    hide_unavailable: true
  }
  const router = createRouter({ history: createMemoryHistory(), routes })
  const w = mount(DownloadProcessingBadge, { props, global: { plugins: [pinia, router] } })
  await flushPromises()
  return { w, asked }
}

describe('DownloadProcessingBadge', () => {
  afterEach(() => vi.unstubAllGlobals())

  it("a library manga's profile: its steps and format, the tip, its processing changed in place", async () => {
    const { w, asked } = await render(
      {
        format: 'CBZ',
        processing: { upscale: { tool: 'waifu2x', scale: 2 }, webp: true, quality: 90 },
        profile: 'Big',
        library: 7
      },
      { provider: 'p', mangaId: 'm' }
    )
    expect(asked[0]).toContain('provider=p')
    expect(w.find('[data-test=download-processing-badge]').text()).toBe(
      'Big: upscale 2× (waifu2x) · WebP 90 · CBZ'
    )
    const badge = w.find('[data-test=download-processing-badge]')
    expect(badge.attributes('title')).toContain(
      "then repacked into a new version (the manga's, profile Big)"
    )
    // the badge is the button: the manga's processing dialog opens here, not on its page
    expect(w.find('a').exists()).toBe(false)
    expect(badge.element.tagName).toBe('BUTTON')
  })

  it("nothing to do: no processing, the server's default to change", async () => {
    const { w } = await render({ format: 'PDF' }, { provider: 'p', mangaId: 'm' })
    expect(w.find('[data-test=download-processing-badge]').text()).toBe('no processing · PDF')
    const badge = w.find('[data-test=download-processing-badge]')
    expect(badge.attributes('title')).toBe(
      "Downloaded as PDF, not processed (the server's default)."
    )
    // the badge links to the setting
    expect(badge.attributes('href')).toContain('download.process.profile')
  })

  it("given steps (an add's own) win, no link", async () => {
    const { w } = await render(
      { format: 'CBZ' },
      { provider: 'p', mangaId: 'm', processing: { split: true } }
    )
    expect(w.find('[data-test=download-processing-badge]').text()).toBe('split · CBZ')
    expect(w.find('a').exists()).toBe(false)
  })

  it('a deleted profile says so', async () => {
    const { w } = await render({ format: 'CBZ', profile_deleted: true, library: 7 }, { library: 7 })
    expect(w.text()).toContain('deleted profile')
  })

  it("asks again when the manga's processing or the default changes, no reload", async () => {
    const { asked } = await render({ format: 'CBZ' }, { library: 7 })
    expect(asked).toHaveLength(1)
    // a manga's processing is the library's (its More → Processing, in any tab or process)
    useChanges().bump()
    await flushPromises()
    expect(asked).toHaveLength(2)
    // the default is a setting (Config)
    const e = { seq: 1, time: '', topic: 'settings', kind: 'changed' }
    ;(useEvents().stream as unknown as { dispatch: (e: unknown) => void }).dispatch(e)
    await flushPromises()
    expect(asked).toHaveLength(3)
  })
})
