import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

import { readableMs, toastMax, toastMin, toastPerChar, useToasts } from '../toasts'

describe('toasts', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.useFakeTimers()
  })
  afterEach(() => vi.useRealTimers())

  it('stays the time it takes to read, longer for warnings and errors', () => {
    expect(readableMs('info', 'Saved')).toBe(toastMin + 5 * toastPerChar)
    expect(readableMs('warning', 'Saved')).toBe((toastMin + 5 * toastPerChar) * 1.5)
    expect(readableMs('danger', 'x'.repeat(2000))).toBe(toastMax)
  })

  it('takes a longer asked time, never a shorter one; 0 stays', () => {
    const t = useToasts()
    const short = t.push('info', 'Saved', 1000)
    const long = t.push('info', 'Saved', 60000)
    const sticky = t.push('info', 'Looking…', 0)
    vi.advanceTimersByTime(readableMs('info', 'Saved'))
    expect(t.list.map((x) => x.id)).toEqual([long, sticky])
    expect(t.list.some((x) => x.id === short)).toBe(false)
    vi.advanceTimersByTime(60000)
    expect(t.list.map((x) => x.id)).toEqual([sticky])
  })

  it('pauses while hovered', () => {
    const t = useToasts()
    const id = t.push('info', 'Saved')
    vi.advanceTimersByTime(1000)
    t.pause(id)
    vi.advanceTimersByTime(60000)
    expect(t.list).toHaveLength(1)
    t.resume(id)
    vi.advanceTimersByTime(readableMs('info', 'Saved') - 1000)
    expect(t.list).toHaveLength(0)
  })
})
