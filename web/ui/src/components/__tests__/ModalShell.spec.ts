import { afterEach, describe, expect, it } from 'vitest'
import { mount, type VueWrapper } from '@vue/test-utils'
import ModalShell from '../ModalShell.vue'
import FormModal from '../FormModal.vue'

const mounted: VueWrapper[] = []
function shell(props: Record<string, unknown>, c: object = ModalShell) {
  const w = mount(c, { props: { title: 'T', open: true, ...props }, attachTo: document.body })
  mounted.push(w)
  return w
}
const esc = () =>
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
async function clickOutside(w: VueWrapper) {
  const m = w.find('.modal')
  await m.trigger('mousedown')
  await m.trigger('click')
}

describe('dialogs close by one rule', () => {
  afterEach(() => mounted.splice(0).forEach((w) => w.unmount()))

  it('closes on the × and escape', async () => {
    const w = shell({})
    await w.find('.btn-close').trigger('click')
    esc()
    expect(w.emitted('close')).toHaveLength(2)
  })

  it('escape closes only the top dialog', () => {
    const under = shell({})
    const top = shell({})
    esc()
    expect(top.emitted('close')).toHaveLength(1)
    expect(under.emitted('close')).toBeUndefined()
  })

  it('a dialog over another: its own backdrop between them dims the lower one, a stronger shadow', () => {
    const under = shell({})
    const top = shell({})
    const z = (w: VueWrapper, sel: string) =>
      Number((w.find(sel).element as HTMLElement).style.zIndex || 0)
    expect(under.find('.modal').classes()).not.toContain('stacked')
    expect(top.find('.modal').classes()).toContain('stacked')
    // the top's backdrop lies over the lower dialog, under the top one
    expect(z(top, '[data-test=modal-backdrop]')).toBeGreaterThan(1055)
    expect(z(top, '.modal')).toBeGreaterThan(z(top, '[data-test=modal-backdrop]'))
    expect(z(under, '.modal')).toBe(0)
  })

  it('a click outside closes only a dismissable one, a click inside never', async () => {
    const info = shell({ dismissable: true })
    await info.find('.modal-body').trigger('click')
    expect(info.emitted('close')).toBeUndefined()
    await clickOutside(info)
    expect(info.emitted('close')).toHaveLength(1)
    info.unmount()
    mounted.splice(0)
    const action = shell({})
    await clickOutside(action)
    expect(action.emitted('close')).toBeUndefined()
  })

  it('a form never closes on a click outside', async () => {
    const w = shell({ submitText: 'Save' }, FormModal)
    await clickOutside(w)
    expect(w.emitted('close')).toBeUndefined()
    expect(w.text()).toContain('Cancel')
  })

  it("can't be closed while busy", async () => {
    const w = shell({ dismissable: true, busy: true })
    await w.find('.btn-close').trigger('click')
    esc()
    await clickOutside(w)
    expect(w.emitted('close')).toBeUndefined()
    expect(w.find('.btn-close').attributes('disabled')).toBeDefined()
  })
})
