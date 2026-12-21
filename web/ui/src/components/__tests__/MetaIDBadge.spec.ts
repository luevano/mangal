import { describe, expect, it } from 'vitest'
import { nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import MetaIDBadge from '../MetaIDBadge.vue'

describe('MetaIDBadge', () => {
  it("shows an automatic binding's score inside the badge, coloured by its band, until approved", async () => {
    const cases: [number, string][] = [
      [0.97, 'match-good'],
      [0.9, 'match-fair'],
      [0.75, 'match-low'],
      [0.5, 'match-bad']
    ]
    for (const [score, cls] of cases) {
      const w = mount(MetaIDBadge, { props: { source: 'al', id: '7', origin: 'automatic', score } })
      const pill = w.find('[data-test="match-pill"]')
      expect(pill.text()).toBe(`${Math.round(score * 100)}%`)
      expect(pill.classes()).toContain(cls)
    }
    const low = mount(MetaIDBadge, {
      props: { source: 'al', id: '7', origin: 'automatic', score: 0.5 }
    })
    expect(low.find('[title]').attributes('title')).toContain('automatic match ')

    const approved = mount(MetaIDBadge, {
      props: { source: 'al', id: '7', origin: 'automatic', score: 0.5, approved: true }
    })
    expect(approved.find('[data-test="match-pill"]').exists()).toBe(false)
    await approved.find('button').trigger('click')
    await nextTick()
    expect(approved.find('[data-test="menu-head-label"]').text()).toContain('50%')
    expect(approved.find('[data-test="menu-head-label"]').text()).toContain('approved')

    const picked = mount(MetaIDBadge, { props: { source: 'al', id: '7', origin: 'picked' } })
    expect(picked.find('[data-test="match-pill"]').exists()).toBe(false)
  })
})
