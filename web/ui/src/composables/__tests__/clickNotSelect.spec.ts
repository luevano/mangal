import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { vClickNotSelect } from '../clickNotSelect'

const block = () => {
  const clicked = vi.fn()
  const w = mount(
    {
      directives: { clickNotSelect: vClickNotSelect },
      setup: () => ({ clicked }),
      template: `<div v-click-not-select @click="clicked"><span data-test="t">Chainsaw Man</span><button data-test="b">x</button></div>`
    },
    { attachTo: document.body }
  )
  return { w, clicked }
}
const select = (el: Element) => {
  const r = document.createRange()
  r.selectNodeContents(el)
  window.getSelection()!.removeAllRanges()
  window.getSelection()!.addRange(r)
}

// a mouse click has a detail (its count), enter's has none
const click = (el: Element, detail: number) =>
  el.dispatchEvent(new MouseEvent('click', { bubbles: true, detail }))

describe('vClickNotSelect', () => {
  it('a plain click passes', async () => {
    const { w, clicked } = block()
    window.getSelection()!.removeAllRanges()
    click(w.find('[data-test=t]').element, 1)
    expect(clicked).toHaveBeenCalledOnce()
    w.unmount()
  })

  it('a click that ends a selection in it is dropped, its buttons and enter still go', async () => {
    const { w, clicked } = block()
    select(w.find('[data-test=t]').element)
    click(w.find('[data-test=t]').element, 1)
    expect(clicked).not.toHaveBeenCalled()
    click(w.find('[data-test=b]').element, 1)
    expect(clicked).toHaveBeenCalledOnce()
    click(w.find('[data-test=t]').element, 0)
    expect(clicked).toHaveBeenCalledTimes(2)
    w.unmount()
  })

  it("a selection elsewhere doesn't stop it", async () => {
    const { w, clicked } = block()
    const p = document.body.appendChild(document.createElement('p'))
    p.textContent = 'elsewhere'
    select(p)
    click(w.find('[data-test=t]').element, 1)
    expect(clicked).toHaveBeenCalledOnce()
    p.remove()
    w.unmount()
  })
})
