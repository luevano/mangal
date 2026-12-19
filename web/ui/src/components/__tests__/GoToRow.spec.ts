import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import GoToRow from '../GoToRow.vue'

const router = createRouter({
  history: createMemoryHistory(),
  routes: ['/', '/run'].map((path) => ({ path, component: { template: '<div/>' } }))
})
const tick = () => new Promise((r) => setTimeout(r, 0))
const table = (to?: string) =>
  mount(
    {
      components: { GoToRow },
      props: ['to'],
      template: `<table><tbody><GoToRow :to="to" label="Run 3"><td>#3</td><td><button data-test="b">x</button></td></GoToRow></tbody></table>`
    },
    { props: { to }, global: { plugins: [router] }, attachTo: document.body }
  )

describe('GoToRow', () => {
  it('goes on a click or enter on the row, not on its buttons', async () => {
    await router.push('/')
    const w = table('/run')
    const tr = w.find('tr')
    expect(tr.attributes('role')).toBe('link')
    expect(tr.attributes('tabindex')).toBe('0')
    expect(tr.attributes('aria-label')).toBe('Run 3')
    expect(tr.findAll('td')).toHaveLength(3)
    expect(tr.find('.goto-chevron').exists()).toBe(true)
    await w.find('[data-test=b]').trigger('click')
    await tick()
    expect(router.currentRoute.value.path).toBe('/')
    await tr.find('td').trigger('click')
    await tick()
    expect(router.currentRoute.value.path).toBe('/run')
    await router.push('/')
    await tr.trigger('keydown', { key: 'Enter' })
    await tick()
    expect(router.currentRoute.value.path).toBe('/run')
    w.unmount()
  })

  it('without to is a plain row, its › cell kept for the columns', () => {
    const w = table()
    const tr = w.find('tr')
    expect(tr.attributes('role')).toBeUndefined()
    expect(tr.findAll('td')).toHaveLength(3)
    expect(tr.find('.goto-chevron').exists()).toBe(false)
    w.unmount()
  })
})
