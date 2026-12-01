import { describe, expect, it } from 'vitest'
import type { HealthFinding } from '@/api/schemas'
import { applyLabel, choiceLabel, choiceList } from '@/composables/health'

const finding = (action: HealthFinding['fix']['action'], details?: string[]): HealthFinding =>
  ({
    check: 'M3',
    category: 'metadata',
    severity: 'warning',
    subject: { kind: 'manga', id: 5, name: 'Dandadan' },
    message: '',
    key: 'M3/manga/5/pick-source',
    details,
    fix: { action }
  }) as HealthFinding

describe('health sources fix', () => {
  it('a pick chooses among its MangaDex mangas, labelled by their details', () => {
    const f = finding({ kind: 'sources', manga: 5, ids: ['d', 'dc'] }, [
      '"Dandadan" (d): 20 chapters (en)',
      '"Dandadan (Colored)" (dc): official colored, 10 chapters (en)'
    ])
    expect(choiceList(f)).toEqual(['d', 'dc'])
    expect(choiceLabel(f, 'dc')).toContain('official colored')
    expect(applyLabel(f)).toBe('Link the one picked')
  })
  it('a match has no choice', () => {
    const f = finding({ kind: 'sources', mangas: [1, 2] })
    expect(choiceList(f)).toEqual([])
    expect(applyLabel(f)).toBe('Link to MangaDex')
  })
})
