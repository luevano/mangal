import { expect, it } from 'vitest'
import { validChapters } from '../chapterRange'

it('takes what the server does', () => {
  for (const s of ['1', '1, 5-6, 10, 11-', '-10', '10.5', 'v2:5', 'v1:1-v2:3'])
    expect(validChapters(s), s).toBe(true)
  for (const s of ['', '1,', '-', 'x', '1--2', '1-2-3', '5 to 6'])
    expect(validChapters(s), s).toBe(false)
})
