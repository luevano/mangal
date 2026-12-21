import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { routes } from '@/router'
import { useStatus } from '@/stores/status'
import type { APIClient, Me } from '@/api/schemas'

const clients: APIClient[] = [
  {
    source: 'anilist',
    name: 'AniList',
    configured: true,
    id: '123',
    secret: true,
    redirect: 'pin',
    redirectUrl: 'https://anilist.co/api/v2/oauth/pin',
    registerUrl: 'https://anilist.co/settings/developer'
  },
  {
    source: 'myanimelist',
    name: 'MyAnimeList',
    configured: false,
    secret: false,
    redirectUrl: 'http://localhost:6969/oauth/mal/callback',
    registerUrl: 'https://myanimelist.net/apiconfig'
  }
]

const admin: Me = {
  name: 'a',
  kind: 'user',
  scopes: ['read', 'progress', 'admin'],
  admin: true,
  hide_unavailable: true
}
const reader: Me = {
  name: 'r',
  kind: 'user',
  scopes: ['read', 'progress'],
  admin: false,
  hide_unavailable: true
}

async function render(me: Me, login?: (body: { wait?: boolean; paste?: string }) => unknown) {
  const sent: { url: string; method: string; body: unknown }[] = []
  vi.stubGlobal('fetch', async (input: Request) => {
    const body = input.method === 'GET' ? undefined : await input.text()
    sent.push({ url: input.url, method: input.method, body: body ? JSON.parse(body) : undefined })
    let out: unknown = []
    if (input.url.includes('/v1/me/accounts/anilist/login') && login)
      out = await login(body ? JSON.parse(body) : {})
    else if (input.url.endsWith('/v1/me/accounts'))
      out = [{ source: 'anilist', name: 'AniList', login: 'code', ready: true }]
    else if (input.url.includes('/v1/accounts/clients'))
      out = input.method === 'GET' ? clients : clients[0]
    else if (input.url.includes('/v1/config/')) out = {}
    return new Response(JSON.stringify(out), { headers: { 'Content-Type': 'application/json' } })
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
  vi.stubGlobal('confirm', () => true)
  vi.resetModules()
  const { default: AccountsView } = await import('../AccountsView.vue')
  const pinia = createPinia()
  setActivePinia(pinia)
  useStatus().me = me
  const router = createRouter({ history: createMemoryHistory(), routes })
  await router.push('/accounts')
  const w = mount(AccountsView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  return { w, sent }
}

describe('AccountsView', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('sets the server’s API clients for an admin, the secret kept unless typed', async () => {
    const { w, sent } = await render(admin)
    await w.find('[data-test=pane-clients]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=api-clients]').text()).toContain(
      'https://anilist.co/api/v2/oauth/pin'
    )
    await w.find('[data-test=client-anilist]').trigger('click')
    expect((w.find('[data-test=client-id]').element as HTMLInputElement).value).toBe('123')
    await w.find('[data-test=client-form] form').trigger('submit')
    await flushPromises()
    const put = sent.find((s) => s.method === 'PUT')
    expect(put?.url).toContain('/v1/accounts/clients/anilist')
    expect(put?.body).toEqual({ id: '123' })

    await w.find('[data-test=redirect-anilist]').setValue('local')
    await flushPromises()
    const redirect = sent.find((s) => s.url.includes('/v1/config/metadata.anilist.redirect'))
    expect(redirect?.body).toEqual({ value: 'local' })
  })

  it('finishes the login by itself when it ends in the browser, the paste field meanwhile', async () => {
    let waits = 0
    const { w, sent } = await render(reader, (b) => {
      if (!b.wait) return { url: 'https://anilist.co/api/v2/oauth/authorize?state=s' }
      waits++
      return waits < 2 ? { waiting: true } : { account: 'nick' }
    })
    await w.find('[data-test=login-anilist]').trigger('click')
    await w.find('[data-test=login-start]').trigger('click')
    await flushPromises()
    await flushPromises()
    expect(waits).toBe(2)
    expect(w.find('[data-test=tracker-login]').exists()).toBe(false)
    expect(sent.filter((s) => s.url.includes('/login')).map((s) => s.body)).toEqual([
      {},
      { wait: true },
      { wait: true }
    ])
  })

  it('keeps the paste field while the login runs', async () => {
    const { w } = await render(reader, (b) =>
      b.wait ? new Promise(() => {}) : { url: 'https://anilist.co/api/v2/oauth/authorize?state=s' }
    )
    await w.find('[data-test=login-anilist]').trigger('click')
    await w.find('[data-test=login-start]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=login-paste]').exists()).toBe(true)
  })

  it('has no API clients for a user who isn’t an admin', async () => {
    const { w, sent } = await render(reader)
    expect(w.find('[data-test=api-clients]').exists()).toBe(false)
    expect(sent.some((s) => s.url.includes('/v1/accounts/clients'))).toBe(false)
  })
})
