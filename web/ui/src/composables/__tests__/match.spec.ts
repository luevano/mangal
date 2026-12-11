import { describe, expect, it } from 'vitest'
import { matchLevel, percent } from '@/composables/match'

describe('matchLevel', () => {
  it('bands from the default cutoff', () => {
    expect(matchLevel(1, 0.85)).toBe('good')
    expect(matchLevel(0.925, 0.85)).toBe('good')
    expect(matchLevel(0.92, 0.85)).toBe('fair')
    expect(matchLevel(0.85, 0.85)).toBe('fair')
    expect(matchLevel(0.84, 0.85)).toBe('low')
    expect(matchLevel(0.7, 0.85)).toBe('low')
    expect(matchLevel(0.69, 0.85)).toBe('bad')
  })
  it('bands from another cutoff', () => {
    expect(matchLevel(0.8, 0.6)).toBe('good')
    expect(matchLevel(0.79, 0.6)).toBe('fair')
    expect(matchLevel(0.6, 0.6)).toBe('fair')
    expect(matchLevel(0.45, 0.6)).toBe('low')
    expect(matchLevel(0.44, 0.6)).toBe('bad')
  })
  it('percent', () => expect(percent(0.724)).toBe('72%'))
})
