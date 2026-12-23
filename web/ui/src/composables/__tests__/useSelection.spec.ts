import { describe, expect, it } from 'vitest'
import { nextTick, ref } from 'vue'
import { useSelection } from '../useSelection'

describe('useSelection', () => {
  it('toggles, selects all the selectable and drops hidden rows', async () => {
    const rows = ref([{ id: 1 }, { id: 2 }, { id: 3, off: true }])
    const s = useSelection(
      rows,
      (r) => r.id,
      (r) => !('off' in r)
    )
    s.toggle(rows.value[0]!)
    expect(s.has(rows.value[0]!)).toBe(true)
    expect(s.some.value).toBe(true)
    // as Gmail's: a partial selection clears, then selects every row
    s.toggleAll()
    expect(s.selected.value.size).toBe(0)
    s.toggleAll()
    expect([...s.selected.value]).toEqual([1, 2])
    expect(s.allSelected.value).toBe(true)
    rows.value = [{ id: 2 }]
    await nextTick()
    expect([...s.selected.value]).toEqual([2])
    s.toggleAll()
    expect(s.selected.value.size).toBe(0)
  })

  it('takes a range with shift, its end moved by the next one', () => {
    const rows = ref([1, 2, 3, 4, 5, 6, 7])
    const s = useSelection(
      rows,
      (n) => n,
      (n) => n !== 3
    )
    const now = () => [...s.selected.value].sort()
    s.toggle(7)
    s.toggle(1)
    s.toggle(5, true)
    expect(now()).toEqual([1, 2, 4, 5, 7])
    s.toggle(4, true)
    expect(now()).toEqual([1, 2, 4, 7])
    // from one unticked: the range is unticked
    s.toggle(2)
    s.toggle(7, true)
    expect(now()).toEqual([1])
    s.clear()
    s.toggle(4, true)
    expect(now()).toEqual([4])
  })
})
