import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import GoToCard from '../GoToCard.vue'

const router = createRouter({
  history: createMemoryHistory(),
  routes: ['/', '/jobs', '/run'].map((path) => ({ path, component: { template: '<div/>' } }))
})
const tick = () => new Promise((r) => setTimeout(r, 0))

describe('GoToCard', () => {
  it('goes to its page on a click or enter; an inner one to its own', async () => {
    await router.push('/')
    const w = mount(
      {
        components: { GoToCard },
        template: `<GoToCard title="Jobs" to="/jobs"><template #side><b>2 running</b></template><GoToCard flat title="Last" to="/run" data-test="inner" /></GoToCard>`
      },
      { global: { plugins: [router] } }
    )
    const card = w.find('.goto-card')
    expect(card.attributes('role')).toBe('link')
    expect(card.attributes('tabindex')).toBe('0')
    expect(card.find('.goto-chevron').exists()).toBe(true)
    expect(card.text()).toContain('2 running')
    await w.find('[data-test=inner]').trigger('click')
    await tick()
    expect(router.currentRoute.value.path).toBe('/run')
    await card.trigger('keydown', { key: 'Enter' })
    await tick()
    expect(router.currentRoute.value.path).toBe('/jobs')
  })

  it('without a page is the same block, not a link', () => {
    const w = mount(GoToCard, { props: { title: 'Server' }, global: { plugins: [router] } })
    expect(w.attributes('role')).toBeUndefined()
    expect(w.attributes('tabindex')).toBeUndefined()
    expect(w.find('.goto-chevron').exists()).toBe(false)
  })
})

describe('GoToCard with buttons inside', () => {
  it('leaves their clicks and enters to them', async () => {
    await router.push('/')
    let clicked = 0
    const w = mount(
      {
        components: { GoToCard },
        setup: () => ({ hit: () => clicked++ }),
        template: `<GoToCard title="Kind" to="/jobs"><template #title><b>Kind</b></template><button data-test="b" @click="hit">Run</button></GoToCard>`
      },
      { global: { plugins: [router] } }
    )
    await w.find('[data-test=b]').trigger('click')
    await w.find('[data-test=b]').trigger('keydown', { key: 'Enter' })
    await tick()
    expect(clicked).toBe(1)
    expect(router.currentRoute.value.path).toBe('/')
    expect(w.find('.goto-title b').text()).toBe('Kind')
    await w.find('.goto-body').trigger('click')
    await tick()
    expect(router.currentRoute.value.path).toBe('/jobs')
  })
})
