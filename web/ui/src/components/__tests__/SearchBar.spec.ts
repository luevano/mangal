import { beforeEach, describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import SearchBar from '../SearchBar.vue'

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
})
