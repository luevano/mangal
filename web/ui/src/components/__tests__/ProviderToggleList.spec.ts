import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { ConfigEntry } from '@/api/schemas'

const entry = (value: unknown): ConfigEntry =>
  ({
    key: 'providers.disabled',
    value,
    default: '',
    description: '',
    secret: false,
    applies: 'now',
    stored: 'db',
    source: { kind: 'db' },
    provider_ids: true
  }) as ConfigEntry

async function mountList(props: {
  entry: ConfigEntry
  editable: boolean
  on?: 'listed' | 'unlisted'
}) {
  vi.stubGlobal('fetch', async () =>
    Response.json([
      { id: 'a', name: 'Alpha', version: '1', disabled: true },
      { id: 'b', name: 'Beta', version: '1', disabled: false }
    ])
  )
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
  const { createPinia, setActivePinia } = await import('pinia')
  setActivePinia(createPinia())
  const { default: ProviderToggleList } = await import('../ProviderToggleList.vue')
  const w = mount(ProviderToggleList, { props })
  await flushPromises()
  return w
}

const checked = (w: Awaited<ReturnType<typeof mountList>>) =>
  w.findAll('input[type=checkbox]').map((i) => (i.element as HTMLInputElement).checked)

describe('ProviderToggleList', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('switches a provider on by leaving it out of the list, keeps and drops ids not installed', async () => {
    const w = await mountList({ entry: entry('a, gone'), editable: true })
    expect(w.findAll('label').map((l) => l.text().trim())).toEqual(['Alpha', 'Beta'])
    expect(checked(w)).toEqual([false, true])
    expect(w.find('[data-test=missing-gone]').text()).toContain('not installed')

    await w.find('[data-test=toggle-a] input').trigger('change')
    await w.find('[data-test=toggle-b] input').trigger('change')
    await w.find('[data-test=drop-gone]').trigger('click')
    expect(w.emitted('change')).toEqual([[['gone']], [['a', 'gone', 'b']], [['a']]])
  })

  it('on listed, read only: an array value too', async () => {
    const w = await mountList({ entry: entry(['b']), editable: false, on: 'listed' })
    expect(checked(w)).toEqual([false, true])
    expect(w.findAll('input').every((i) => (i.element as HTMLInputElement).disabled)).toBe(true)
    expect(w.find('[data-test^=drop-]').exists()).toBe(false)
  })

  it('the store tells installed and disabled ids', async () => {
    await mountList({ entry: entry(''), editable: true })
    const { useProviders } = await import('@/stores/providers')
    const p = useProviders()
    expect([
      p.isDisabled('a'),
      p.isDisabled('b'),
      p.isInstalled('b'),
      p.isInstalled('gone')
    ]).toEqual([true, false, true, false])
    expect(p.enabled.map((x) => x.id)).toEqual(['b'])
  })
})
