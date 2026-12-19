import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import MangaCard from '../MangaCard.vue'

const manga = { id: 'b1', title: 'Berserk', cover: '', url: '' }

describe('MangaCard', () => {
  it('opens on a click or enter, with the › when it goes to a page', async () => {
    let clicks = 0
    const w = mount(MangaCard, { props: { manga, goes: true }, attrs: { onClick: () => clicks++ } })
    expect(w.attributes('role')).toBe('link')
    expect(w.attributes('tabindex')).toBe('0')
    expect(w.find('.goto-chevron').exists()).toBe(true)
    await w.trigger('click')
    await w.trigger('keydown', { key: 'Enter' })
    expect(clicks).toBe(2)
  })

  it('a pick has no ›', () => {
    const w = mount(MangaCard, { props: { manga } })
    expect(w.attributes('role')).toBe('button')
    expect(w.find('.goto-chevron').exists()).toBe(false)
  })
})
