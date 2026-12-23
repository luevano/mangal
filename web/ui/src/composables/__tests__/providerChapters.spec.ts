import { describe, expect, it } from 'vitest'
import type { ProviderChapter } from '@/api/schemas'
import { markListed, missingChapters, withReads } from '../providerChapters'

const ch = (number: number, o: Partial<ProviderChapter> = {}): ProviderChapter => ({
  volume: 0,
  number,
  title: String(number),
  downloaded: false,
  reads: 0,
  ...o
})
const nextOf = (l: ProviderChapter[]) => l.find((c) => c.next)?.number

describe('withReads', () => {
  // the bug: listed with 1 read (next 2), then 2 marked read: the pill said nothing new
  it('moves next past a read marked since the list', () => {
    const list = [
      ch(1, { downloaded: true, reads: 1 }),
      ch(2, { downloaded: true, next: true }),
      ch(3)
    ]
    const library = [
      { volume: 0, number: 1, reads: 1 },
      { volume: 0, number: 2, reads: 1 }
    ]
    const out = withReads(list, library)
    expect(nextOf(out)).toBe(3)
    expect(out[1]!.reads).toBe(1)
  })

  it('skips the unavailable, none after the last read, the first when nothing is read', () => {
    expect(
      nextOf(withReads([ch(1, { reads: 1 }), ch(2, { unavailable: 'external' }), ch(3)], []))
    ).toBe(3)
    expect(nextOf(withReads([ch(1), ch(2, { reads: 1, next: true })], []))).toBeUndefined()
    expect(nextOf(withReads([ch(2), ch(1)], []))).toBe(1)
  })
})

describe('markListed', () => {
  it('applies a mark of one chapter, up to one, and unread', () => {
    const list = [ch(1), ch(2), ch(3, { volume: 2 })]
    expect(markListed(list, '2', false).map((c) => c.reads)).toEqual([0, 1, 0])
    expect(markListed(list, '-2', false).map((c) => c.reads)).toEqual([1, 1, 0])
    expect(markListed(list, 'v2:3', false).map((c) => c.reads)).toEqual([0, 0, 1])
    expect(markListed(markListed(list, '-3', false), '1,3', true).map((c) => c.reads)).toEqual([
      0, 1, 0
    ])
    // read then the pill: 3 after the mark of 2
    expect(nextOf(withReads(markListed(list, '-2', false), []))).toBe(3)
  })
})

describe('missingChapters', () => {
  it('takes one chapter of a number, the other volume only by volume', () => {
    const list = [
      ch(1, { volume: 1, downloaded: true }),
      ch(1, { volume: 2, downloaded: true, volume_extra: true }),
      ch(2, { volume: 1 }),
      ch(2, { volume: 2, volume_extra: true })
    ]
    const picks = (byVolume: boolean) =>
      missingChapters(list, byVolume).map((c) => `${c.volume}:${c.number}`)
    expect(picks(false)).toEqual(['1:2'])
    expect(picks(true)).toEqual(['2:1', '1:2', '2:2'])
  })
})
