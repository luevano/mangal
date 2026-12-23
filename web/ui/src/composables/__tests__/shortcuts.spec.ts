import { beforeEach, expect, it, vi } from 'vitest'
import { defineComponent, h, nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import {
  clashes,
  loadShortcuts,
  setShortcuts,
  settings,
  shortcuts,
  useShortcuts,
  vShortcut,
  waiting
} from '../shortcuts'

const { GET, PUT } = vi.hoisted(() => ({ GET: vi.fn(), PUT: vi.fn(async () => ({})) }))
vi.mock('@/api/client', () => ({
  default: { GET, PUT },
  ok: async (r: Promise<unknown>) => r
}))
beforeEach(async () => {
  GET.mockResolvedValue({ value: null })
  await loadShortcuts()
})

it('runs a key, a pair and ctrl+k; not while typing, over a popup, or once gone', () => {
  const ran = vi.fn()
  const C = defineComponent({
    setup() {
      useShortcuts(() =>
        ['r', 'g l', 'mod+k', '?'].map((keys) => ({
          keys,
          what: keys,
          group: 'page',
          run: () => ran(keys)
        }))
      )
      return () => h('input')
    }
  })
  const w = mount(C, { attachTo: document.body })
  const press = (key: string, init = {}, on: EventTarget = document) => {
    ran.mockClear()
    on.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, ...init }))
    return ran.mock.calls.map((c) => c[0])
  }
  expect(press('r')).toEqual(['r'])
  expect(press('?', { shiftKey: true })).toEqual(['?'])
  expect(press('g')).toEqual([])
  expect(press('l')).toEqual(['g l'])
  expect(press('l')).toEqual([])
  press('g')
  expect(press('r')).toEqual([])
  expect(press('r')).toEqual(['r'])
  press('g')
  expect(waiting.value).toBe('g')
  press('Escape')
  expect(waiting.value).toBe('')
  expect(press('l')).toEqual([])
  vi.useFakeTimers()
  press('g')
  vi.advanceTimersByTime(6000)
  vi.useRealTimers()
  expect(waiting.value).toBe('')
  expect(press('r', { ctrlKey: true })).toEqual([])
  // [ or / typed with AltGr
  expect(press('?', { ctrlKey: true, altKey: true, modifierAltGraph: true })).toEqual(['?'])
  expect(press('r', { altKey: true })).toEqual([])
  const input = w.find('input').element
  input.type = 'checkbox'
  expect(press('r', {}, input)).toEqual(['r'])
  input.type = 'text'
  expect(press('r', {}, input)).toEqual([])
  expect(press('k', { ctrlKey: true }, input)).toEqual(['mod+k'])
  const popup = document.body.appendChild(document.createElement('div'))
  popup.setAttribute('role', 'dialog')
  expect(press('r')).toEqual([])
  popup.remove()
  w.unmount()
  expect(press('r')).toEqual([])
})

it('both switches: the keys off, or only their badges; anything saved that is odd is the default', async () => {
  const root = document.documentElement.classList
  expect(root.contains('keys-on')).toBe(true)
  setShortcuts({ shown: false })
  await nextTick()
  expect([settings.value, root.contains('keys-on')]).toEqual([{ on: true, shown: false }, false])
  expect(PUT).toHaveBeenLastCalledWith(
    '/v1/me/ui/{key}',
    expect.objectContaining({ body: { value: { on: true, shown: false } } })
  )
  for (const value of ['x', 3, [], { shown: 'yes' }]) {
    GET.mockResolvedValue({ value })
    await loadShortcuts()
    expect(settings.value).toEqual({ on: true, shown: true })
  }
  GET.mockResolvedValue({ value: { on: false } })
  await loadShortcuts()
  await nextTick()
  expect(root.contains('keys-on')).toBe(false)
})

it('v-shortcut: clicks its button while it is there and enabled, not in a popup', async () => {
  const clicked = vi.fn()
  const w = mount(
    {
      directives: { shortcut: vShortcut },
      props: ['what', 'disabled', 'gone'],
      methods: { clicked },
      template: `<button v-if="!gone" v-shortcut="what && { keys: 'x', what }" :disabled="disabled" @click="clicked" />
        <div role="dialog"><button v-shortcut="{ keys: 'y', what: 'in a popup' }" /></div>`
    },
    { props: { what: 'one' }, attachTo: document.body }
  )
  const list = () => shortcuts.value.map((s) => `${s.keys} ${s.what}`)
  const button = () => w.find('button').element
  expect([list(), button().dataset.key]).toEqual([['x one'], 'x'])
  await w.setProps({ what: 'two' })
  expect(list()).toEqual(['x two'])
  document.querySelector('[role=dialog]')!.remove()
  const press = () => document.dispatchEvent(new KeyboardEvent('keydown', { key: 'x' }))
  press()
  expect(clicked).toHaveBeenCalledTimes(1)
  setShortcuts({ on: false })
  press()
  setShortcuts({ on: true })
  await w.setProps({ disabled: true })
  press()
  expect(clicked).toHaveBeenCalledTimes(1)
  await w.setProps({ what: '' })
  expect([list(), button().dataset.key]).toEqual([[], undefined])
  await w.setProps({ what: 'three' })
  await w.setProps({ gone: true })
  expect(list()).toEqual([])
})

it('a key used twice, or that also starts a pair, is told', () => {
  const of = (...keys: string[]) =>
    clashes(keys.map((k) => ({ keys: k, what: k, group: 'page', run: () => {} })))
  expect(of('a', 'g l', 'g a', 'mod+k')).toEqual([])
  expect(of('a', 'b', 'a')).toEqual(['a'])
  expect(of('g', 'g l')).toEqual(['g'])
})
