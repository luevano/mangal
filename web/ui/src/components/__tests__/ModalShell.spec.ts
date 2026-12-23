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

  it('a dialog over another takes its place, with a way back to it', async () => {
    const under = shell({ title: 'Under' })
    const top = shell({ title: 'Top' })
    await under.vm.$nextTick()
    expect(under.find('.modal').classes()).toContain('covered')
    expect(top.find('.modal').classes()).not.toContain('covered')
    expect(under.find('[data-test=modal-back]').exists()).toBe(false)
    expect(top.find('[data-test=modal-back]').text()).toBe('Back to Under')
    await top.find('[data-test=modal-back]').trigger('click')
    expect(top.emitted('close')).toHaveLength(1)
    await top.setProps({ open: false } as object)
    expect(under.find('.modal').classes()).not.toContain('covered')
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
