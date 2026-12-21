import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ThemePicker from '@/components/ThemePicker.vue'
import { choice, initTheme, resolve } from '@/composables/theme'

// a device in light or dark (matchMedia), its change listeners to fire by hand
let dark = false
let listeners: (() => void)[] = []
// the API: the user's UI pref
const net = vi.hoisted(() => ({
  calls: [] as { method: string; url: string; body?: unknown }[],
  pref: null as unknown
}))
vi.mock('@/api/client', () => ({
  default: {
    GET: async (url: string, o: { params: { path: { key: string } } }) => {
      net.calls.push({ method: 'GET', url: url.replace('{key}', o.params.path.key) })
      return { data: { value: net.pref }, response: new Response() }
    },
    PUT: async (url: string, o: { params: { path: { key: string } }; body: unknown }) => {
      net.calls.push({ method: 'PUT', url: url.replace('{key}', o.params.path.key), body: o.body })
      return { response: new Response(null, { status: 204 }) }
    }
  },
  ok: async (p: Promise<{ data: unknown }>) => (await p).data
}))

function device(isDark: boolean) {
  dark = isDark
  listeners.forEach((l) => l())
}
const root = () => document.documentElement
const themeOf = () => [root().getAttribute('data-bs-theme'), root().getAttribute('data-mg-theme')]

beforeEach(() => {
  localStorage.clear()
  listeners = []
  net.calls = []
  net.pref = null
  dark = false
  vi.stubGlobal('matchMedia', () => ({
    get matches() {
      return dark
    },
    addEventListener: (_: string, l: () => void) => listeners.push(l)
  }))
})
afterEach(() => vi.unstubAllGlobals())

async function picker() {
  const w = mount(ThemePicker, { attachTo: document.body })
  await flushPromises()
  await w.find('[data-test=theme]').trigger('click')
  return w
}

describe('theme', () => {
  it('resolves System by the device, a theme by its id', () => {
    expect(resolve('system', true).id).toBe('dark')
    expect(resolve('system', false).id).toBe('light')
    expect(resolve('dark', false).base).toBe('dark')
    expect(resolve('gone', true).id).toBe('dark')
  })

  it('follows the device live on System', () => {
    initTheme()
    expect(choice.value).toBe('system')
    expect(themeOf()).toEqual(['light', 'light'])
    device(true)
    expect(themeOf()).toEqual(['dark', 'dark'])
  })

  it('keeps a stored choice whatever the device says', () => {
    localStorage.setItem('mangal.theme', 'light')
    dark = true
    initTheme()
    expect(themeOf()).toEqual(['light', 'light'])
    device(true)
    expect(themeOf()).toEqual(['light', 'light'])
  })

  it('picks a theme: applied, stored on the device and for the user', async () => {
    initTheme()
    const w = await picker()
    expect(w.find('[data-test=theme-system]').classes()).toContain('active')
    await w.find('[data-test=theme-dark]').trigger('click')
    await flushPromises()
    expect(themeOf()).toEqual(['dark', 'dark'])
    expect(localStorage.getItem('mangal.theme')).toBe('dark')
    expect(localStorage.getItem('mangal.theme-base')).toBe('dark')
    expect(net.calls[net.calls.length - 1]).toEqual({
      method: 'PUT',
      url: '/v1/me/ui/theme',
      body: { value: 'dark' }
    })

    await w.find('[data-test=theme]').trigger('click')
    await w.find('[data-test=theme-system]').trigger('click')
    await flushPromises()
    expect(localStorage.getItem('mangal.theme')).toBeNull()
    expect(themeOf()).toEqual(['light', 'light'])
    expect(net.calls[net.calls.length - 1]!.body).toEqual({ value: null })
    w.unmount()
  })

  it("takes the user's choice on a device without one, never over the device's", async () => {
    net.pref = 'dark'
    initTheme()
    mount(ThemePicker)
    await flushPromises()
    expect(themeOf()).toEqual(['dark', 'dark'])
    expect(net.calls.filter((c) => c.method === 'PUT')).toEqual([])

    localStorage.setItem('mangal.theme', 'light')
    initTheme()
    net.calls = []
    mount(ThemePicker)
    await flushPromises()
    expect(net.calls).toEqual([])
    expect(themeOf()).toEqual(['light', 'light'])
  })
})
