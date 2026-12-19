import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { defineComponent, h, ref } from 'vue'
import type { ProcessingChoice } from '@/composables/processing'

const profiles = [
  {
    id: 1,
    name: 'Upscaled',
    global: true,
    processing: { upscale: { tool: 'waifu2x', scale: 2 }, webp: true },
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
  },
  // a removed user's, in a manager's list
  {
    id: 3,
    name: 'WebP',
    global: false,
    ownerless: true,
    processing: { webp: true },
    created: '',
    updated: ''
  }
]

async function setup(admin = false) {
  setActivePinia(createPinia())
  const calls: { method: string; url: string; body?: unknown }[] = []
  const list = [...profiles]
  vi.stubGlobal('fetch', async (input: Request) => {
    const body =
      input.method === 'GET' || input.method === 'DELETE' ? undefined : await input.json()
    calls.push({ method: input.method, url: new URL(input.url).pathname, body })
    if (input.method === 'POST') {
      const p = {
        id: 9,
        name: body.name,
        global: !!body.global,
        mine: !body.global,
        owner: 'ana',
        processing: body.processing,
        created: '',
        updated: ''
      }
      list.push(p)
      return Response.json(p)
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
    scopes: admin ? ['read', 'manage', 'admin'] : ['read', 'manage'],
    admin,
    hide_unavailable: true
  }
  const { default: ProcessingPicker } = await import('../ProcessingPicker.vue')
  const choice = ref<ProcessingChoice>({ pick: 'manga' })
  const Host = defineComponent(
    () => () =>
      h(ProcessingPicker, {
        modelValue: choice.value,
        'onUpdate:modelValue': (c: ProcessingChoice) => (choice.value = c),
        idPrefix: 't',
        manga: { split: true, split_mode: 'fold' },
        info: {
          default: { webp: true, quality: 80 },
          upscalers: [{ tool: 'waifu2x', key: 'tools.waifu2x.path', ready: true }]
        }
      })
  )
  const w = mount(Host, {
    attachTo: document.body,
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } }
  })
  await flushPromises()
  return { w, calls, choice }
}

describe('ProcessingPicker', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    document.body.innerHTML = ''
  })

  it('offers none, the manga, the default, the profiles grouped and custom, with what each does as badges', async () => {
    const { w, choice } = await setup()
    const sel = w.find('[data-test=processing-pick]')
    expect(sel.findAll('option').map((o) => o.text())).toEqual([
      'None',
      "This manga's (split at the fold)",
      'Server default (WebP 80)',
      'Upscaled',
      'Split',
      'WebP · no owner',
      'Custom steps'
    ])
    expect(sel.findAll('optgroup').map((g) => g.attributes('label'))).toEqual([
      'Global profiles',
      'My profiles',
      "Other users' profiles"
    ])
    const steps = () => w.findAll('[data-test=processing-step]').map((b) => b.text())
    expect(steps()).toEqual(['split at the fold'])
    await sel.setValue('profile:1')
    expect(choice.value).toEqual({ pick: 'profile', profile: 1 })
    expect(steps()).toEqual(['upscale 2× (waifu2x)', 'WebP 90'])
    expect(w.find('[data-test=profile-global]').exists()).toBe(true)
    // an upscale: the memory it takes, in general without the chapter's info
    expect(w.find('[data-test=processing-memory]').attributes('title')).toContain('held in memory')
    expect(w.find('[data-test=processing-memory]').attributes('title')).toContain(
      "the upscaler program's own memory"
    )
    await sel.setValue('default')
    expect(steps()).toEqual(['WebP 80'])
  })

  it('saves custom steps as a profile and picks it', async () => {
    const { w, calls, choice } = await setup()
    await w.find('[data-test=processing-pick]').setValue('custom')
    // custom starts from what was picked (the manga's)
    expect((w.find('[data-test=processing-split]').element as HTMLInputElement).checked).toBe(true)
    await w.find('[data-test=processing-webp]').setValue(true)
    await w.find('[data-test=processing-save-as]').trigger('click')
    await w.find('[data-test=processing-save-name]').setValue('Mine')
    await w.find('[data-test=processing-save]').trigger('click')
    await flushPromises()
    expect(calls.find((c) => c.method === 'POST')!.body).toEqual({
      name: 'Mine',
      processing: { split: true, split_mode: 'fold', webp: true }
    })
    expect(choice.value).toEqual({ pick: 'profile', profile: 9 })
    expect(w.find('[data-test=processing-pick] optgroup[label="My profiles"]').text()).toContain(
      'Mine'
    )
  })

  it('opens the profiles on top, and picks the one saved there once closed', async () => {
    const { w, choice } = await setup()
    await w.find('[data-test=processing-manage]').trigger('click')
    await flushPromises()
    const dialog = document.body.querySelector('[data-test=profiles-dialog]')!
    expect(dialog).not.toBeNull()
    // outside the dialog it was opened from (its form)
    expect(w.element.contains(dialog)).toBe(false)
    expect(dialog.querySelectorAll('[data-test=profile-row]')).toHaveLength(3)
    // a global one isn't a non-admin's to change
    expect(dialog.querySelector('[data-test=profile-edit-1]')).toBeNull()
    ;(dialog.querySelector('[data-test=profile-new]') as HTMLButtonElement).click()
    await flushPromises()
    const name = document.body.querySelector('[data-test=profile-name]') as HTMLInputElement
    name.value = 'Fresh'
    name.dispatchEvent(new Event('input'))
    document.body.querySelector('[data-test=profile-form] form')!.dispatchEvent(new Event('submit'))
    await flushPromises()
    ;(dialog.querySelector('.btn-close') as HTMLButtonElement).click()
    await flushPromises()
    expect(choice.value).toEqual({ pick: 'profile', profile: 9 })
    expect(document.body.querySelector('[data-test=profiles-dialog]')).toBeNull()
  })
  it('shows a profile without an owner as such, and a deleted one', async () => {
    const { w, choice } = await setup()
    const sel = w.find('[data-test=processing-pick]')
    await sel.setValue('profile:3')
    expect(w.find('[data-test=profile-ownerless]').text()).toBe('no owner')
    choice.value = { pick: 'profile', profile: 99 }
    await flushPromises()
    expect((sel.element as HTMLSelectElement).selectedOptions[0]!.text).toBe('Deleted profile')
    expect(w.find('[data-test=profile-deleted]').text()).toContain('its downloads fail')
    expect(w.find('[data-test=profile-ownerless]').exists()).toBe(false)
  })
})
