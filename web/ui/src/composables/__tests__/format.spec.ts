import { describe, expect, it } from 'vitest'
import { chaptersLabel } from '../format'

describe('chaptersLabel', () => {
  it('says chapter for one, chapters for ranges', () => {
    expect(chaptersLabel('117')).toBe('chapter 117')
    expect(chaptersLabel('12.5')).toBe('chapter 12.5')
    expect(chaptersLabel('1-79, 117')).toBe('chapters 1-79, 117')
  })
})
