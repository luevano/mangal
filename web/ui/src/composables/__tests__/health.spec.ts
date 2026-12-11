import { describe, expect, it } from 'vitest'
import type { HealthFinding } from '@/api/schemas'
import { applyLabel, choiceLabel, choiceList, stepLinks } from '@/composables/health'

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

describe('health steps', () => {
  it('link to the page that does them, without the fix button\'s', () => {
    const f = finding({ kind: 'hold', watch: 4, mark: 'hiatus' })
    f.fix.steps = [
      { kind: 'hold', watch: 4, mark: 'hiatus' },
      { kind: 'relink', watch: 4, provider: 'mango-mangadex' },
      { kind: 'config-set', key: 'watch.notify', value: 'none' },
      { kind: 'delete', paths: ['/dl/x/.libmangal.json'] }
    ]
    expect(stepLinks(f)).toEqual([
      { label: 'Re-link on mango-mangadex', to: { name: 'watch', params: { id: 4 } } },
      { label: 'Set watch.notify', to: { name: 'config', query: { q: 'watch.notify' } } }
    ])
  })
})
