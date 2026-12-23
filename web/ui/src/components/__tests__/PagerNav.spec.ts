import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { setShortcuts } from '@/composables/shortcuts'
import PagerNav from '../PagerNav.vue'

it('[ and ] turn the pages, not past the ends; a nested list has no keys', async () => {
  setShortcuts({ on: true })
  const pager = (nested: boolean) => {
    const w = mount(PagerNav, {
      props: {
        total: 25,
        size: 10,
        nested,
        modelValue: 0,
        'onUpdate:modelValue': (v: number) => w.setProps({ modelValue: v })
      }
    })
    return w
  }
  const inner = pager(true)
  const w = pager(false)
  const press = async (key: string) => {
    document.dispatchEvent(new KeyboardEvent('keydown', { key }))
    await w.vm.$nextTick()
    return w.props('modelValue')
  }
  expect(await press('[')).toBe(0)
  expect(await press(']')).toBe(10)
  expect(await press(']')).toBe(20)
  expect(await press(']')).toBe(20)
  expect(await press('[')).toBe(10)
  expect(inner.props('modelValue')).toBe(0)
  w.unmount()
  inner.unmount()
})
