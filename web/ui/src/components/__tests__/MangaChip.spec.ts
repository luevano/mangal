import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import MangaChip from '../MangaChip.vue'

const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: { template: '<div/>' } }, { path: '/library/:id', name: 'library-manga', component: { template: '<div/>' } }] })

describe('MangaChip', () => {
  it('says navigate (the dialog closes), then goes to the library manga', async () => {
    await router.push('/')
    const w = mount(MangaChip, { props: { id: 7, title: 'Berserk' }, global: { plugins: [router] } })
    expect(w.element.tagName).toBe('BUTTON')
    expect(w.text()).toContain('Berserk')
    expect(w.attributes('aria-label')).toBe('Berserk: go to its page')
    await w.trigger('click')
    await flushPromises()
    expect(w.emitted('navigate')).toHaveLength(1)
    expect(router.currentRoute.value.path).toBe('/library/7')
  })

  it('without a title names its id', () => {
    const w = mount(MangaChip, { props: { id: 3 }, global: { plugins: [router] } })
    expect(w.text()).toContain('library manga 3')
  })
})
