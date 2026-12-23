import { describe, expect, it } from 'vitest'
import { hasVolumes, volumeOrder } from '../chapterColumns'

describe('volumeOrder', () => {
  const sorted = (list: string[]) => {
    const chapters = list.map((s) => {
      const [volume, number] = s.split(':').map(Number)
      return { volume: volume!, number: number! }
    })
    const by = volumeOrder(chapters)
    return chapters.sort((a, b) => by(a) - by(b)).map((c) => `${c.volume}:${c.number}`)
  }

  it('sorts by volume, then number', () => {
    expect(sorted(['2:1', '1:2', '2:2', '1:1'])).toEqual(['1:1', '1:2', '2:1', '2:2'])
  })
  it('keeps a chapter without a volume where its number is', () => {
    expect(sorted(['0:5', '2:4', '0:3', '1:1', '2:3', '0:0.5'])).toEqual([
      '0:0.5',
      '1:1',
      '0:3',
      '2:3',
      '2:4',
      '0:5'
    ])
  })
  it('says when the volumes are worth a column', () => {
    expect(
      hasVolumes([
        { volume: 1, number: 1 },
        { volume: 0, number: 2 }
      ])
    ).toBe(false)
    expect(
      hasVolumes([
        { volume: 1, number: 1 },
        { volume: 2, number: 1 }
      ])
    ).toBe(true)
  })
})
