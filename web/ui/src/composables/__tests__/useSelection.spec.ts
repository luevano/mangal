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
})
