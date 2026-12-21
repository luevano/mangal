import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StackedBar from '../StackedBar.vue'
import { size } from '@/composables/format'

const MB = 1e6
const pieces = (...values: number[]) =>
  values.map((value, i) => ({ key: 'p' + i, label: 'Piece ' + i, value }))

function mounted(values: number[]) {
  const w = mount(StackedBar, {
    props: { pieces: pieces(...values), label: 'the bar', format: size, other: 20 * MB }
  })
  w.setProps({ 'onUpdate:active': (v: string[]) => w.setProps({ active: v }) })
  return w
}

const keys = (w: ReturnType<typeof mount>) =>
  w.findAll('.stacked-piece').map((p) => p.attributes('data-test'))

// the last active the bar set
const last = (w: ReturnType<typeof mount>) => {
  const all = w.emitted('update:active')!
  return all[all.length - 1]
}

describe('StackedBar', () => {
  it('groups the pieces under 20 MB into Other, two at least', () => {
    expect(keys(mounted([500 * MB, 5 * MB, 19 * MB, 20 * MB]))).toEqual([
      'piece-p0',
      'piece-p3',
      'piece-other'
    ])
    // one small piece stays itself
    expect(keys(mounted([500 * MB, 5 * MB, 20 * MB]))).toEqual(['piece-p0', 'piece-p1', 'piece-p2'])
    const w = mounted([500 * MB, 5 * MB, 19 * MB])
    expect(w.find('[data-test=piece-other]').classes()).toContain('stacked-other')
    expect(w.find('[data-test=piece-other]').attributes('aria-label')).toBe(
      'Other (Piece 1, Piece 2): 24 MB, 5%'
    )
    expect(w.find('[data-test=legend-other]').text()).toBe('Other')
  })

  it('keeps a piece its colour when others are hidden, zero ones dropped', () => {
    const w = mounted([0, 300 * MB, 0, 100 * MB])
    expect(keys(w)).toEqual(['piece-p1', 'piece-p3'])
    expect(w.find('[data-test=piece-p1]').classes()).toContain('stacked-c2')
    expect(w.find('[data-test=piece-p3]').classes()).toContain('stacked-c4')
    expect(w.find('[data-test=piece-p1]').attributes('aria-label')).toBe('Piece 1: 300 MB, 75%')
  })

  it('draws one piece whole, nothing for a total of 0', () => {
    expect(keys(mounted([0, 7 * MB]))).toEqual(['piece-p1'])
    expect(mounted([0, 0]).find('[data-test=stacked-bar]').exists()).toBe(false)
    expect(mounted([]).find('[data-test=stacked-bar]').exists()).toBe(false)
  })

  it('highlights on hover and focus, both ways, no tooltip', async () => {
    const w = mounted([500 * MB, 5 * MB, 19 * MB, 100 * MB])
    const piece = w.find('[data-test=piece-p3]')
    expect(piece.attributes('tabindex')).toBe('0')
    expect(piece.attributes('title')).toBeUndefined()
    await piece.trigger('focus')
    expect(last(w)).toEqual([['p3']])
    expect(w.find('[data-test=piece-p3]').classes()).toContain('stacked-on')
    expect(w.find('[data-test=legend-p3]').classes()).toContain('stacked-on')
    expect(w.find('[data-test=piece-p3] .stacked-pop').text()).toBe('Piece 3')
    expect(w.find('.stacked').classes()).toContain('stacked-any')
    await piece.trigger('blur')
    expect(last(w)).toEqual([[]])
    // Other stands for its pieces; the legend sets the same
    await w.find('[data-test=legend-other]').trigger('mouseenter')
    expect(last(w)).toEqual([['p1', 'p2']])
    // the page hovering one of Other's rows: Other lights up with that one's name
    await w.setProps({ active: ['p2'] })
    expect(w.find('[data-test=piece-other]').classes()).toContain('stacked-on')
    expect(w.find('[data-test=piece-other] .stacked-pop').text()).toBe('Piece 2')
    expect(w.find('[data-test=piece-p0]').classes()).not.toContain('stacked-on')
  })
})
