import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SearchBar from '../SearchBar.vue'
import client from '@/api/client'
import { useRecentSearches } from '@/stores/recentSearches'

vi.mock('@/api/client', async (original) => ({
  ...(await original<object>()),
  default: {
    GET: vi.fn(async () => ({ data: ['akira', 'berserk'], response: new Response() })),
    POST: vi.fn(async () => ({ response: new Response() })),
    DELETE: vi.fn(async () => ({ response: new Response() }))
  }
}))
vi.mock('@/stores/status', () => ({ useStatus: () => ({ allows: () => true }) }))

describe('SearchBar', () => {
  beforeEach(() => {
    localStorage.clear()
    setActivePinia(createPinia())
  })

  it('searches on enter or the button, clears with the red ✕', async () => {
    const w = mount(SearchBar, {
      props: { modelValue: '', 'onUpdate:modelValue': (v: string) => w.setProps({ modelValue: v }) }
    })
    expect(w.find('[data-test=search-clear]').exists()).toBe(false)
    expect(w.find('[data-test=search-filters]').exists()).toBe(false)
    await w.find('input').setValue('  berserk ')
    await w.find('input').trigger('keydown', { key: 'Enter' })
    await w.find('[data-test=search-submit]').trigger('click')
    expect(w.emitted('submit')).toEqual([['berserk'], ['berserk']])
    await w.find('[data-test=search-clear]').trigger('click')
    expect(w.props('modelValue')).toBe('')
  })

  it('live: no Search button, the text is the search', async () => {
    const w = mount(SearchBar, { props: { live: true, modelValue: 'x' } })
    expect(w.find('[data-test=search-submit]').exists()).toBe(false)
    await w.find('input').trigger('keydown', { key: 'Enter' })
    expect(w.emitted('submit')).toBeUndefined()
  })

  it('picks: the funnel holds the providers, its count once some are off', async () => {
    const w = mount(SearchBar, { props: { picks: 'k', pickIds: ['a', 'b'] } })
    await w.find('[data-test=search-filters]').trigger('click')
    expect(w.findAll('[data-test=provider-filter] label').map((l) => l.text().trim())).toEqual([
      'a',
      'b'
    ])
    expect(w.find('[data-test=search-filters]').text()).toBe('')
    await w.find('[data-test=filter-value-b]').setValue(false)
    expect(w.find('[data-test=search-filters]').text()).toBe('1/2')
    expect(w.find('[data-test=search-filters]').classes()).toContain('filter-on')
  })

  it('history: the last searches on focus, narrowed by typing, picked, forgotten', async () => {
    const w = mount(SearchBar, {
      props: {
        history: 'mangas' as const,
        modelValue: 'One Piece',
        'onUpdate:modelValue': (v: string) => w.setProps({ modelValue: v })
      }
    })
    const input = w.find('input')
    const shown = () => w.findAll('[data-test=recent-search]').map((r) => r.text())
    expect(shown()).toEqual([])
    await input.trigger('focus')
    await flushPromises()
    // a filled-in title hides none of them
    expect(shown()).toEqual(['akira', 'berserk'])
    await input.setValue('ber')
    expect(shown()).toEqual(['berserk'])
    await input.trigger('keydown', { key: 'ArrowDown' })
    await input.trigger('keydown', { key: 'Enter' })
    expect(w.emitted('submit')).toEqual([['berserk']])
    expect(shown()).toEqual([])
    expect(client.POST).toHaveBeenCalledWith(
      '/v1/me/searches/{kind}',
      expect.objectContaining({ body: { query: 'berserk' } })
    )
    await input.trigger('click')
    await flushPromises()
    await w.find('[data-test=recent-remove]').trigger('click')
    expect(shown()).toEqual(['berserk'])
    expect(w.emitted('submit')).toHaveLength(1)
    await w.find('[data-test=recent-clear]').trigger('click')
    expect(shown()).toEqual([])
    expect(client.DELETE).toHaveBeenLastCalledWith(
      '/v1/me/searches/{kind}',
      expect.objectContaining({ params: { path: { kind: 'mangas' }, query: { q: undefined } } })
    )
  })

  it('history: a list that arrives after a new search does not drop it', async () => {
    let arrive: (list: unknown) => void
    vi.mocked(client.GET).mockReturnValueOnce(new Promise((r) => (arrive = r)) as never)
    const recent = useRecentSearches()
    const loading = recent.load('mangas')
    recent.add('mangas', 'bleach')
    arrive!({ data: ['naruto'], response: new Response() })
    await loading
    expect(recent.lists.mangas).toEqual(['bleach'])
  })
})
