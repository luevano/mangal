import { describe, expect, it } from 'vitest'
import { ago, chaptersLabel } from '../format'

describe('chaptersLabel', () => {
  it('says chapter for one, chapters for ranges', () => {
    expect(chaptersLabel('117')).toBe('chapter 117')
    expect(chaptersLabel('12.5')).toBe('chapter 12.5')
    expect(chaptersLabel('1-79, 117')).toBe('chapters 1-79, 117')
  })
})

describe('ago', () => {
  it('goes from seconds to years', () => {
    const at = (sec: number) => new Date(Date.now() - sec * 1000).toISOString()
    expect(ago(at(30))).toBe('30s ago')
    expect(ago(at(3 * 86400))).toBe('3d ago')
    expect(ago(at(90 * 86400))).toBe('3mo ago')
    expect(ago(at(800 * 86400))).toBe('2y ago')
    expect(ago(new Date(Date.now() + 2 * 3600 * 1000).toISOString())).toBe('in 2h')
  })
})
