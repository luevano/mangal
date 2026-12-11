import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'
import SelectAllCheckbox from '../SelectAllCheckbox.vue'
import { useSelection } from '@/composables/useSelection'

describe('SelectAllCheckbox', () => {
  it('clears a partial selection and shows unticked, then ticks all', async () => {
    const rows = ref([{ id: 1 }, { id: 2 }])
    const sel = useSelection(rows, (r) => r.id)
    sel.toggle(rows.value[0]!)
    const w = mount(SelectAllCheckbox, { props: { sel } })
    const box = w.find('input').element as HTMLInputElement
    expect(box.indeterminate).toBe(true)
    // a click: the browser ticks it first
    box.checked = true
    await w.find('input').trigger('change')
    expect(sel.selected.value.size).toBe(0)
    expect(box.checked).toBe(false)
    box.checked = true
    await w.find('input').trigger('change')
    expect(sel.allSelected.value).toBe(true)
    expect(box.checked).toBe(true)
  })
})
