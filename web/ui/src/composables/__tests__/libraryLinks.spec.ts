import { describe, expect, it } from 'vitest'
import type { Binding } from '@/api/schemas'
import { libraryBadges } from '@/composables/libraryLinks'

const b = (x: Partial<Binding>) => x as Binding

describe('libraryBadges', () => {
  it('one badge per site and id, its origin, the folder for ids no source has, conflicts', () => {
    const out = libraryBadges(
      [
        b({
          provider: 'mp',
          manga_id: '1',
          source: 'al',
          id: '10',
          default: true,
          origin: 'automatic',
          score: 0.9
        }),
        b({ provider: 'md', manga_id: '2', source: 'al', id: '10', origin: 'picked' }),
        b({ provider: 'md', manga_id: '2', source: 'kt', id: '5', origin: 'picked' }),
        b({ provider: 'mp', manga_id: '1', source: 'kt', id: '6', origin: 'provided' })
      ],
      [
        { source: 'al', id: '10' },
        { source: 'mal', id: '7' }
      ] as never,
      (p) => p.toUpperCase()
    )
    const by = (s: string, id: string) => out.find((m) => m.source === s && m.id === id)!
    expect(out).toHaveLength(4)
    // an unapproved match wins over a pick: it's the one to look at
    expect(by('al', '10')).toMatchObject({ origin: 'automatic', default: true, own: true })
    expect(by('al', '10').conflict).toBe(false)
    expect(by('mal', '7')).toMatchObject({ origin: 'folder', own: true })
    expect(by('kt', '5')).toMatchObject({ origin: 'picked', conflict: true, own: false })
    expect(by('kt', '6').why).toContain('MP 1')
  })
})
