import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'

describe('ProfilesView', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('lists the profiles with who uses them; an admin edits a global one, removing asks first', async () => {
    setActivePinia(createPinia())
    const calls: { method: string; url: string; body?: unknown }[] = []
    let list = [
      {
        id: 1,
        name: 'Upscaled',
        global: true,
        default: true,
        processing: { webp: true },
        used_by: [{ manga: 4, title: 'Berserk' }],
        created: '',
        updated: ''
      },
      {
        id: 2,
        name: 'Split',
        global: false,
        owner: 'ana',
        mine: true,
        processing: { split: true },
        created: '',
        updated: ''
      }
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      const url = new URL(input.url).pathname
      const body = input.method === 'PUT' ? await input.json() : undefined
      calls.push({ method: input.method, url, body })
      if (url.endsWith('/library/processing')) return Response.json({ default: {}, upscalers: [] })
      if (input.method === 'PUT') return Response.json({ ...list[0], ...body })
      if (input.method === 'DELETE') {
        list = list.filter((p) => p.id !== 2)
        return new Response(null, { status: 204 })
      }
      return Response.json(list)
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
    useStatus().me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'manage', 'admin'],
      admin: true,
      hide_unavailable: true
    }
    const { useConfirm } = await import('@/stores/confirm')
    const { default: ProfilesView } = await import('../ProfilesView.vue')
    const { routes } = await import('@/router')
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/config/profiles')
    const w = mount(ProfilesView, { attachTo: document.body, global: { plugins: [router] } })
    await flushPromises()
    const rows = w.findAll('[data-test=profile-row]')
    expect(rows).toHaveLength(2)
    expect(rows[0]!.text()).toContain('global')
    expect(rows[0]!.text()).toContain('server default')
    expect(rows[0]!.find('[data-test=manga-chip]').text()).toContain('Berserk')

    await w.find('[data-test=profile-edit-1]').trigger('click')
    await w.find('[data-test=profile-name]').setValue('Upscaled 2')
    await w.find('[data-test=processing-split]').setValue(true)
    await w.find('[data-test=profile-form] form').trigger('submit')
    await flushPromises()
    expect(calls.find((c) => c.method === 'PUT')).toEqual({
      method: 'PUT',
      url: '/api/v1/library/processing/profiles/1',
      body: { name: 'Upscaled 2', processing: { webp: true, split: true } }
    })

    const ask = vi.spyOn(useConfirm(), 'ask').mockResolvedValue(true)
    await w.find('[data-test=profile-remove-2]').trigger('click')
    await flushPromises()
    expect(ask).toHaveBeenCalledWith(expect.objectContaining({ verb: 'Remove', danger: true }))
    expect(calls.some((c) => c.method === 'DELETE' && c.url.endsWith('/profiles/2'))).toBe(true)
    expect(w.findAll('[data-test=profile-row]')).toHaveLength(1)
  })
  it('shows one without an owner; a manager gives it to a user, an admin makes it global', async () => {
    setActivePinia(createPinia())
    const calls: { method: string; url: string; body?: unknown }[] = []
    const lastPut = () => calls.filter((c) => c.method === 'PUT').reverse()[0]!.body
    const list = [
      {
        id: 3,
        name: 'WebP',
        global: false,
        ownerless: true,
        processing: { webp: true },
        used_by: [{ manga: 4, title: 'Berserk' }],
        created: '',
        updated: ''
      },
      {
        id: 4,
        name: 'Split',
        global: false,
        owner: 'bob',
        processing: { split: true },
        created: '',
        updated: ''
      }
    ]
    vi.stubGlobal('fetch', async (input: Request) => {
      const url = new URL(input.url).pathname
      const body = input.method === 'PUT' ? await input.json() : undefined
      calls.push({ method: input.method, url, body })
      if (url.endsWith('/library/processing')) return Response.json({ default: {}, upscalers: [] })
      if (url.endsWith('/v1/users')) return Response.json([{ name: 'bob' }])
      if (input.method === 'PUT') return Response.json({ ...list[0], ...body })
      return Response.json(list)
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
    const st = useStatus()
    st.me = {
      name: 'ana',
      kind: 'user',
      scopes: ['read', 'manage'],
      admin: false,
      hide_unavailable: true
    }
    const { default: ProfilesView } = await import('../ProfilesView.vue')
    const { routes } = await import('@/router')
    const router = createRouter({ history: createMemoryHistory(), routes })
    await router.push('/config/profiles')
    const w = mount(ProfilesView, { attachTo: document.body, global: { plugins: [router] } })
    await flushPromises()
    const rows = w.findAll('[data-test=profile-row]')
    expect(rows[0]!.find('[data-test=profile-ownerless]').text()).toBe('no owner')
    expect(rows[1]!.find('[data-test=profile-owner]').text()).toBe("bob's")

    // a manager: types the user, no Global
    await w.find('[data-test=profile-edit-3]').trigger('click')
    expect(w.find('[data-test=profile-ownerless-help]').exists()).toBe(true)
    expect(w.find('[data-test=profile-owner-global]').exists()).toBe(false)
    await w.find('[data-test=profile-owner-input]').setValue('bob')
    await w.find('[data-test=profile-form] form').trigger('submit')
    await flushPromises()
    expect(lastPut()).toEqual({ name: 'WebP', processing: { webp: true }, owner: 'bob' })

    // an admin: Global; the same owner again changes nothing
    st.me = { ...st.me, scopes: ['read', 'manage', 'admin'], admin: true }
    await w.find('[data-test=profile-edit-4]').trigger('click')
    await w.find('[data-test=profile-form] form').trigger('submit')
    await flushPromises()
    expect(lastPut()).toEqual({ name: 'Split', processing: { split: true } })
    await w.find('[data-test=profile-edit-4]').trigger('click')
    await w.find('[data-test=profile-owner-global]').setValue(true)
    await w.find('[data-test=profile-form] form').trigger('submit')
    await flushPromises()
    expect(lastPut()).toEqual({ name: 'Split', processing: { split: true }, global: true })
  })
})
