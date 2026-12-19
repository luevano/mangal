import { describe, expect, it } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import MangaChip from '../MangaChip.vue'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: { template: '<div/>' } },
    { path: '/library/:id/:slug?', name: 'library-manga', component: { template: '<div/>' } }
  ]
})

describe('MangaChip', () => {
  it('says navigate (the dialog closes), then goes to the library manga', async () => {
    await router.push('/')
    const w = mount(MangaChip, {
      props: { id: 7, title: 'Berserk' },
      global: { plugins: [router] }
    })
    expect(w.element.tagName).toBe('BUTTON')
    expect(w.text()).toContain('Berserk')
    expect(w.attributes('aria-label')).toBe('Berserk: go to its page')
    await w.trigger('click')
    await flushPromises()
    expect(w.emitted('navigate')).toHaveLength(1)
    expect(router.currentRoute.value.path).toBe('/library/7')
  })

  it('without a title is a reference by its id', () => {
    const w = mount(MangaChip, { props: { id: 3 }, global: { plugins: [router] } })
    expect(w.text()).toBe('#3')
    expect(w.attributes('data-test')).toBe('manga-ref')
  })

  it('a reference: book icon, id/slug, the title on hover, goes to its page with the slug', async () => {
    await router.push('/')
    const w = mount(MangaChip, {
      props: { id: 11, slug: 'shingeki-no-kyojin', title: 'Attack on Titan' },
      global: { plugins: [router] }
    })
    expect(w.text()).toBe('11/shingeki-no-kyojin')
    expect(w.attributes('title')).toBe('Attack on Titan')
    expect(w.find('.bi-book').exists()).toBe(true)
    await w.trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/library/11/shingeki-no-kyojin')
  })
})
